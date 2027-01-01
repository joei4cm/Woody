"""One offline CLI turn. Embedded by harness.go, never run on the host."""
import http.server
import json
import os
import subprocess
import sys
import tempfile
import threading


def driver(harness, endpoint, home):
    # Model names here select the local CLI protocol/template only. The
    # host pins the actual provider and billable model before the CLI starts.
    env = dict(PATH=os.environ['PATH'], HOME=home, TMPDIR='/tmp',
               LANG='C.UTF-8', TERM='dumb', NO_COLOR='1',
               RAYON_NUM_THREADS='2', TOKIO_WORKER_THREADS='2',
               UV_THREADPOOL_SIZE='2', BUN_JSC_useConcurrentJIT='0')
    if harness == 'codex':
        env.update(CODEX_HOME=home, WOODY_KEY='offline')
        return ['codex', 'exec', '--json', '--sandbox', 'read-only',
                '--ephemeral', '--skip-git-repo-check', '--model', 'gpt-5.4',
                '--no-subagents', '--no-read-memories', '--web-search', 'disabled',
                '-c', 'model_provider="woody"',
                '-c', 'model_providers.woody={name="woody",base_url="' +
                endpoint + '/v1",wire_api="responses",env_key="WOODY_KEY",'
                'stream_max_retries=0,request_max_retries=0}',
                '-c', 'features.shell_tool=false', '-'], env
    if harness == 'claude':
        env.update(ANTHROPIC_BASE_URL=endpoint, ANTHROPIC_API_KEY='offline',
                   CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC='1',
                   CLAUDE_CODE_DISABLE_AUTO_MEMORY='1')
        return ['claude', '-p', '--safe-mode', '--setting-sources', '',
                '--disable-slash-commands',
                '--no-session-persistence', '--strict-mcp-config',
                '--permission-mode', 'dontAsk', '--output-format', 'json',
                '--model', 'claude-sonnet-4-6', '--tools', ''], env
    if harness != 'opencode':
        raise ValueError()
    config = dict(
        enabled_providers=['woody'], permission='deny', autoupdate=False,
        provider=dict(woody=dict(
            npm='@ai-sdk/openai-compatible', name='Woody',
            options=dict(baseURL=endpoint + '/v1', apiKey='offline'),
            models=dict(worker=dict(name='worker', limit=dict(context=65536, output=2048))))))
    env.update(OPENCODE_CONFIG_CONTENT=json.dumps(config),
               OPENCODE_DISABLE_MODELS_FETCH='1',
               OPENCODE_DISABLE_DEFAULT_PLUGINS='1',
               OPENCODE_DISABLE_AUTOUPDATE='1',
               OPENCODE_DISABLE_PROJECT_CONFIG='1',
               OPENCODE_DISABLE_LSP_DOWNLOAD='1')
    return ['opencode', 'run', '--pure', '--format', 'json', '--title',
            'Woody', '-m', 'woody/worker'], env


def texts(content):
    if isinstance(content, str):
        return [content]
    return [c['text'] for c in content if c.get('type') in ('input_text', 'text')]


def instructions(harness, body, prompt):
    messages = body['input' if harness == 'codex' else 'messages']
    if messages[-1].get('role') != 'user' or texts(messages[-1]['content'])[-1:] != [prompt]:
        raise ValueError()
    # Only carry the harness's implementation guidance. Never
    # relay metadata, tool definitions, environment context or billing headers.
    blocks = texts(body.get('instructions') or body.get('system') or [])
    for msg in messages:
        if msg.get('role') in ('developer', 'system'):
            blocks.extend(texts(msg['content']))
    # Keep whole lines only. The CLI can have local tool and permissions
    # policy in the same section as its coding conventions. Favor omissions
    # over passing control instructions or disclosing CLI environment data.
    prefixes = {
        'codex': ('Fix the problem at the root cause', 'Avoid unneeded complexity',
                  'Keep changes consistent', 'Do not use one-letter variable names',
                  'Do not attempt to fix unrelated bugs', 'When testing, your philosophy'),
        'claude': ('Prefer editing existing files', 'Be careful not to introduce',
                   "Don't add features", 'Default to writing no comments',
                   'Avoid backwards-compatibility hacks'),
        'opencode': ('When making changes to files', 'NEVER assume that a given library',
                     'When you create a new component', 'When you edit a piece of code',
                     'Always follow security best practices'),
    }[harness]
    snippets = []
    for block in blocks:
        for line in block.splitlines():
            line = line.strip().removeprefix('- ')
            if line.startswith(prefixes) and line not in snippets:
                if len('\n'.join(snippets + [line]).encode()) <= 4096:
                    snippets.append(line)
    if not snippets:
        raise ValueError()
    return '\n'.join(snippets)


def response(harness, text):
    if harness == 'claude':
        start = dict(id='msg_1', type='message', role='assistant', content=[],
                     model='claude-sonnet-4-6', stop_reason=None, stop_sequence=None,
                     usage=dict(input_tokens=0, output_tokens=0))
        yield dict(type='message_start', message=start)
        yield dict(type='content_block_start', index=0, content_block=dict(type='text', text=''))
        yield dict(type='content_block_delta', index=0, delta=dict(type='text_delta', text=text))
        yield dict(type='content_block_stop', index=0)
        yield dict(type='message_delta', delta=dict(stop_reason='end_turn', stop_sequence=None),
                   usage=dict(output_tokens=0))
        yield dict(type='message_stop')
    elif harness == 'codex':
        start = dict(id='resp_1', object='response', status='in_progress', output=[])
        item = dict(type='message', id='msg_1', role='assistant', content=[], status='in_progress')
        yield dict(type='response.created', response=start)
        yield dict(type='response.output_item.added', output_index=0, item=item)
        yield dict(type='response.output_text.delta', output_index=0, item_id='msg_1',
                   content_index=0, delta=text)
        end = dict(item, status='completed', content=[dict(type='output_text', text=text)])
        yield dict(type='response.output_item.done', output_index=0, item=end)
        yield dict(type='response.completed', response=dict(start, status='completed', output=[end]))
    else:
        for delta, reason in [(dict(role='assistant', content=text), None), ({}, 'stop')]:
            yield dict(id='chatcmpl_1', object='chat.completion.chunk', model='worker', created=1,
                       choices=[dict(index=0, delta=delta, finish_reason=reason)])


def frame():
    raw = sys.stdin.buffer.readline(1 << 20)
    if not raw.endswith(b'\n'):
        raise ValueError()
    return json.loads(raw)


class DriverRequest(http.server.BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def do_POST(self):
        s = self.server
        path = {'codex': '/v1/responses', 'claude': '/v1/messages',
                'opencode': '/v1/chat/completions'}[s.harness]
        if self.path.split('?')[0] != path or s.used:
            self.send_error(403)
            return
        try:
            n = int(self.headers['Content-Length'])
            if not 0 < n <= 512 << 10:
                raise ValueError()
            body = json.loads(self.rfile.read(n))
            if body.get('stream') is not True:
                raise ValueError()
            system = instructions(s.harness, body, s.prompt)
        except (KeyError, TypeError, ValueError, AttributeError, StopIteration, IndexError):
            self.send_error(400)
            return
        # HTTPServer serializes requests. A retry or background title request
        # can never consume another grant, even after a broken connection.
        s.used = True
        print(json.dumps(dict(system=system, prompt=s.prompt), ensure_ascii=False), flush=True)
        text = frame()['text']
        self.send_response(200)
        self.send_header('Content-Type', 'text/event-stream')
        self.end_headers()
        for event in response(s.harness, text):
            if 'type' in event:
                self.wfile.write(('event: ' + event['type'] + '\n').encode())
            self.wfile.write(('data: ' + json.dumps(event) + '\n\n').encode())
        if s.harness == 'opencode':
            self.wfile.write(b'data: [DONE]\n\n')
        s.reply = text


def extract(harness, output):
    if harness == 'claude':
        event = json.loads(output)
        if event.get('type') != 'result' or event.get('is_error') is not False:
            raise ValueError()
        return event['result']
    parts = []
    complete = False
    for line in output.splitlines():
        event = json.loads(line)
        kind = event.get('type')
        if complete:
            raise ValueError()
        if harness == 'codex':
            if kind in ('thread.started', 'turn.started'):
                continue
            if kind == 'turn.completed':
                complete = True
                continue
            if kind != 'item.completed':
                raise ValueError()
            item = event['item']
            if item['type'] == 'error' and item.get('severity') == 'warning':
                continue
            if item['type'] != 'agent_message':
                raise ValueError()
            parts.append(item['text'])
        elif kind == 'text':
            parts.append(event['part']['text'])
        elif kind == 'step_finish' and event['part']['reason'] == 'stop':
            complete = True
        elif kind != 'step_start':
            raise ValueError()
    if not complete or not parts:
        raise ValueError()
    return ''.join(parts)


def main():
    req = frame()
    with tempfile.TemporaryDirectory(dir='/tmp') as home, \
            tempfile.TemporaryDirectory(dir='/tmp') as work, \
            tempfile.TemporaryFile(dir='/tmp') as output, \
            http.server.HTTPServer(('127.0.0.1', 0), DriverRequest) as server:
        server.harness = req['harness']
        server.prompt = req['prompt']
        server.used = False
        server.reply = None
        args, env = driver(server.harness, 'http://127.0.0.1:' + str(server.server_port), home)
        # Wait for the last SSE write and the reply assignment before checking
        # the CLI result. Never race interpreter shutdown with a daemon still
        # using the stdio bridge. The container timeout bounds a stalled peer.
        worker = threading.Thread(target=server.serve_forever, args=(0.05,))
        worker.start()
        try:
            run = subprocess.run(args, env=env, cwd=work, input=server.prompt.encode(),
                                 stdout=output, stderr=subprocess.DEVNULL, timeout=90)
        finally:
            server.shutdown()
            worker.join()
        if run.returncode or not server.reply or output.tell() > 2 << 20:
            raise ValueError()
        output.seek(0)
        result = extract(server.harness, output.read())
        if result.strip() != server.reply.strip():
            raise ValueError()
        print(json.dumps(dict(result=result), ensure_ascii=False), flush=True)


if __name__ == '__main__':
    try:
        main()
    except Exception:
        sys.exit(1)
