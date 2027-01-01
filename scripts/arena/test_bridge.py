"""Offline checks for the embedded bridge. No drivers or Docker needed."""
import http.client
import http.server
import importlib.util
import io
import json
import os
from pathlib import Path
import threading
import unittest
from unittest.mock import patch

source = Path(__file__).resolve().parents[2] / 'internal/arena/bridge.py'
spec = importlib.util.spec_from_file_location('bridge', source)
bridge = importlib.util.module_from_spec(spec)
spec.loader.exec_module(bridge)


class DriverBridge(unittest.TestCase):
    def test_fixed_commands_and_isolated_environment(self):
        for harness in ('codex', 'claude', 'opencode'):
            with self.subTest(harness=harness), patch.dict(os.environ, {
                'API_KEY': 'host-secret', 'ANTHROPIC_API_KEY': 'host-secret',
                'HTTPS_PROXY': 'host-secret', 'CODEX_HOME': 'host-secret',
            }):
                url = 'http://127.0.0.1:9876'
                args, env = bridge.driver(harness, url, '/tmp/home')
                self.assertEqual(args[0], harness)
                self.assertEqual(env['HOME'], '/tmp/home')
                self.assertNotIn('host-secret', repr((args, env)))
                self.assertIn(url, repr((args, env)))
                self.assertNotIn('dangerously', repr(args))
        with self.assertRaises(ValueError):
            bridge.driver('custom', 'http://127.0.0.1:9876', '/tmp/home')

    def test_instructions(self):
        for harness, cue in [('codex', 'Avoid unneeded complexity'),
                             ('opencode', 'When making changes to files'),
                             ('claude', 'Prefer editing existing files')]:
            with self.subTest(harness=harness):
                guide = '- ' + cue + ' 示例\n- Run a command'
                msgs = [{'role': 'user', 'content': [
                    {'type': 'text', 'text': 'environment'},
                    {'type': 'text', 'text': '需求'},
                ]}]
                if harness == 'claude':
                    body = dict(messages=msgs, system=[
                        dict(type='text', text='billing token'),
                        dict(type='text', text=guide)])
                elif harness == 'codex':
                    body = dict(input=[dict(role='developer', content=guide)] + msgs)
                else:
                    body = dict(messages=[dict(role='system', content=guide)] + msgs)
                self.assertEqual(bridge.instructions(harness, body, '需求'), cue + ' 示例')
                for text in ('environment', '其他请求'):
                    with self.assertRaises(ValueError):
                        bridge.instructions(harness, body, text)
        with self.assertRaises(ValueError):
            bridge.instructions('claude', dict(messages=msgs, system='unknown version'), '需求')

    def test_one_grant(self):
        # An auxiliary request is denied without blocking the actual grant.
        reply = '{"edits":[]}\n\nevent: stop\n'
        with http.server.HTTPServer(('127.0.0.1', 0), bridge.DriverRequest) as s:
            s.harness, s.prompt, s.used = 'opencode', 'hello', False
            thread = threading.Thread(target=s.serve_forever, args=(0.02,), daemon=True)
            thread.start()

            def send(prompt, path='/v1/chat/completions'):
                data = dict(stream=True, messages=[
                    dict(role='system', content='When making changes to files, preserve style.'),
                    dict(role='user', content=prompt)])
                c = http.client.HTTPConnection('127.0.0.1', s.server_port, timeout=2)
                try:
                    c.request('POST', path, json.dumps(data))
                    r = c.getresponse()
                    return r.status, r.read()
                finally:
                    c.close()

            with patch.object(bridge, 'frame', return_value={'text': reply}) as receive, \
                    patch('sys.stdout', new_callable=io.StringIO) as out:
                try:
                    self.assertEqual(send('hello', '/token_count')[0], 403)
                    self.assertEqual(send('generate a title')[0], 400)
                    self.assertFalse(s.used)
                    self.assertFalse(out.getvalue())
                    code, body = send('hello')
                    self.assertEqual(code, 200)
                    self.assertNotIn(b'\nevent: stop', body)
                    self.assertEqual(send('hello')[0], 403)
                    self.assertEqual(json.loads(out.getvalue())['prompt'], 'hello')
                    receive.assert_called_once()
                    self.assertEqual(s.reply, reply)
                finally:
                    s.shutdown()
                    thread.join()

    def test_parse_cli_result(self):
        for name, event in [
                ('codex', dict(type='item.completed', item=dict(type='agent_message', text='ok'))),
                ('claude', dict(type='result', result='ok', is_error=False)),
                ('opencode', dict(type='text', part=dict(text='ok')))]:
            raw = json.dumps(event).encode()
            if name != 'claude':
                with self.assertRaises(ValueError):
                    bridge.extract(name, raw)
                finish = (dict(type='turn.completed') if name == 'codex' else
                          dict(type='step_finish', part=dict(reason='stop')))
                raw += b'\n' + json.dumps(finish).encode()
            self.assertEqual(bridge.extract(name, raw), 'ok')
            with self.assertRaises(ValueError):
                bridge.extract(name, b'{"type":"error"}')
            with self.assertRaises(ValueError):
                bridge.extract(name, b'{"type":"tool_use"}')


if __name__ == '__main__':
    unittest.main()
