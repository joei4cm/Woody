"""Native offline arena. Appended to bridge.py in the CLI container."""

# CLI tools execute in a fresh process with no host stream, project path,
# API key, or configurable command. They can only redeem the single action
# currently outstanding in their private container's loopback bridge.
MCP = r'''
import http.client
import json
import sys

tool = dict(name="step", description="Use one approved project capability in the isolated trial.",
            inputSchema=dict(type="object", additionalProperties=False, required=["action"],
                             properties=dict(action=dict(type="string"))))
while raw := sys.stdin.buffer.readline(512 << 10):
    if not raw.endswith(b'\n'):
        raise ValueError()
    msg = json.loads(raw)
    if 'id' not in msg:
        continue
    method = msg["method"]
    reply = dict(jsonrpc="2.0", id=msg["id"])
    if method == "initialize":
        reply["result"] = dict(protocolVersion=msg["params"]["protocolVersion"],
                               capabilities=dict(tools={}),
                               serverInfo=dict(name="woody", version="1.0.0"))
    elif method == "tools/list":
        reply["result"] = dict(tools=[tool])
    elif method == "tools/call" and msg["params"]["name"] == "step":
        conn = http.client.HTTPConnection("127.0.0.1", int(sys.argv[1]), timeout=130)
        conn.request("POST", "/step", json.dumps(msg["params"]["arguments"]))
        response = conn.getresponse()
        if response.status != 200:
            raise ValueError()
        reply["result"] = dict(content=[dict(type="text", text=response.read().decode())])
        conn.close()
    elif method == "ping":
        reply["result"] = {}
    else:
        reply["error"] = dict(code=-32601, message="Method not found")
    print(json.dumps(reply), flush=True)
'''


def agent_driver(harness, port, home):
    args, env = driver(harness, 'http://127.0.0.1:' + str(port), home)
    path = os.path.join(home, 'step.py')
    with open(path, 'x') as script:
        script.write(MCP)
    command = [sys.executable, '-I', '-B', '-u', path, str(port)]
    if harness == 'codex':
        # The ephemeral cwd is empty. Trust only our fixed MCP command.
        args[-1:-1] = ['-c', 'mcp_servers.woody={command=' +
                       json.dumps(command[0]) + ',args=' + json.dumps(command[1:]) +
                       ',required=true,tool_timeout_sec=130,tools={step={approval_mode="approve"}}}']
    elif harness == 'claude':
        # Safe mode disables all MCP servers. Supply exactly this one,
        # retaining strict-mcp-config, no built-in tools, and dontAsk.
        args.remove('--safe-mode')
        cfg = dict(mcpServers=dict(woody=dict(command=command[0], args=command[1:])))
        args.extend(['--mcp-config', json.dumps(cfg), '--allowedTools', 'mcp__woody__step'])
    else:
        args.remove('--pure')
        cfg = json.loads(env['OPENCODE_CONFIG_CONTENT'])
        cfg['mcp'] = dict(woody=dict(type='local', command=command, enabled=True, timeout=130000))
        cfg['permission'] = {'*': 'deny', 'woody_step': 'allow'}
        env['OPENCODE_CONFIG_CONTENT'] = json.dumps(cfg)
    return args, env


def tool_response(harness, turn, action):
    """Emit exactly one fixed MCP tool call via the CLI's own protocol."""
    ident = str(turn)
    args = json.dumps(dict(action=action))
    if harness == 'codex':
        start = dict(id='resp_' + ident, object='response', status='in_progress', output=[])
        item = dict(type='function_call', id='fc_' + ident, call_id='call_' + ident,
                    namespace='mcp__woody', name='step', arguments='', status='in_progress')
        yield dict(type='response.created', response=start)
        yield dict(type='response.output_item.added', output_index=0, item=item)
        yield dict(type='response.function_call_arguments.delta', output_index=0,
                   item_id=item['id'], delta=args)
        yield dict(type='response.function_call_arguments.done', output_index=0,
                   item_id=item['id'], arguments=args)
        end = dict(item, status='completed', arguments=args)
        yield dict(type='response.output_item.done', output_index=0, item=end)
        yield dict(type='response.completed', response=dict(start, status='completed', output=[end]))
    elif harness == 'claude':
        events = list(response(harness, ''))
        events[0]['message']['id'] = 'msg_' + ident
        events[1]['content_block'] = dict(type='tool_use', id='toolu_' + ident,
                                         name='mcp__woody__step', input={})
        events[2]['delta'] = dict(type='input_json_delta', partial_json=args)
        events[4]['delta']['stop_reason'] = 'tool_use'
        yield from events
    else:
        call = dict(index=0, type='function', id='call_' + ident,
                    function=dict(name='woody_step', arguments=args))
        for delta, reason in [(dict(role='assistant', tool_calls=[call]), None),
                              ({}, 'tool_calls')]:
            yield dict(id='chatcmpl_' + ident, object='chat.completion.chunk',
                       model='worker', created=1, choices=[dict(index=0, delta=delta, finish_reason=reason)])


def acknowledged(harness, message, turn, receipt):
    """The provider never sees the receipt. Only a native tool result counts."""
    ident = str(turn)
    if harness == 'claude':
        if message.get('role') != 'user':
            return False
        for block in message['content']:
            if (block.get('type') == 'tool_result' and not block.get('is_error')
                    and block.get('tool_use_id') == 'toolu_' + ident):
                return any(receipt in text for text in texts(block['content']))
        return False
    if harness == 'codex':
        return (message.get('type') == 'function_call_output'
                and message.get('call_id') == 'call_' + ident
                and any(receipt in text for text in texts(message['output'])))
    return (message.get('role') == 'tool' and message.get('tool_call_id') == 'call_' + ident
            and receipt in message['content'])


class AgentRequest(DriverRequest):
    # Bound reads from a child that stalls partway through its request.
    timeout = 15

    def do_POST(self):
        s = self.server
        try:
            size = int(self.headers['Content-Length'])
            if not 0 < size <= 1 << 20:
                raise ValueError()
            body = json.loads(self.rfile.read(size))
            if self.path == '/step':
                data = self.redeem(body).encode()
                self.send_response(200)
                self.send_header('Content-Type', 'text/plain; charset=utf-8')
                self.end_headers()
                self.wfile.write(data)
                return
            path = {'codex': '/v1/responses', 'claude': '/v1/messages',
                    'opencode': '/v1/chat/completions'}[s.harness]
            if self.path.split('?')[0] != path or body.get('stream') is not True:
                self.send_error(403)
                return
            events = self.respond(body)
            self.send_response(200)
            self.send_header('Content-Type', 'text/event-stream')
            self.end_headers()
            for event in events:
                if 'type' in event:
                    self.wfile.write(('event: ' + event['type'] + '\n').encode())
                self.wfile.write(('data: ' + json.dumps(event) + '\n\n').encode())
            if s.harness == 'opencode':
                self.wfile.write(b'data: [DONE]\n\n')
        except (KeyError, TypeError, ValueError, AttributeError, IndexError):
            self.send_error(400)

    def redeem(self, body):
        s = self.server
        if s.pending is None or body != {'action': s.pending}:
            raise ValueError()
        pending, s.pending = s.pending, None
        print(json.dumps(dict(action=json.loads(pending))), flush=True)
        result = frame()
        s.done = result.get('done') is True
        s.receipt = os.urandom(16).hex()
        return s.receipt + '\n' + result['observation']

    def respond(self, body):
        s = self.server
        if s.pending is not None or s.finished:
            raise ValueError()
        if s.turn == 0:
            s.guide = instructions(s.harness, body, s.prompt)
        else:
            # Refuse retries and background calls. Only the next request
            # carrying the preceding CLI tool receipt can get a fresh grant.
            messages = body['input' if s.harness == 'codex' else 'messages']
            if not s.receipt or not acknowledged(s.harness, messages[-1], s.turn, s.receipt):
                raise ValueError()
        if s.done:
            s.finished = True
            return response(s.harness, 'done')
        if s.turn >= 5:
            raise ValueError()
        s.receipt = None
        s.turn += 1
        print(json.dumps(dict(system=s.guide, prompt=s.prompt), ensure_ascii=False), flush=True)
        action = frame()['action']
        if action['tool'] not in ('search', 'read', 'edit', 'test'):
            raise ValueError()
        s.pending = json.dumps(action, ensure_ascii=False, separators=(',', ':'))
        return tool_response(s.harness, s.turn, s.pending)


def agent_main():
    req = frame()
    with tempfile.TemporaryDirectory(dir='/tmp') as home, \
            tempfile.TemporaryDirectory(dir='/tmp') as work, \
            http.server.HTTPServer(('127.0.0.1', 0), AgentRequest) as server:
        server.harness = req['harness']
        server.prompt = req['prompt']
        server.turn = 0
        server.pending = server.receipt = None
        server.done = server.finished = False
        args, env = agent_driver(server.harness, server.server_port, home)
        worker = threading.Thread(target=server.serve_forever, args=(0.05,))
        worker.start()
        try:
            run = subprocess.run(args, env=env, cwd=work, input=server.prompt.encode(),
                                 stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=285)
        finally:
            server.shutdown()
            worker.join()
        if run.returncode or not server.finished:
            raise ValueError()
        print(json.dumps(dict(result='done')), flush=True)


if __name__ == '__main__':
    try:
        agent_main()
    except Exception:
        sys.exit(1)
