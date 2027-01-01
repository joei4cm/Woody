"""Offline checks for the model → CLI → MCP → isolated project handoff."""
import http.server
import io
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import threading
import types
import unittest
from unittest.mock import patch

root = Path(__file__).resolve().parents[2] / 'internal/arena'
bridge = types.ModuleType('autonomous_bridge')
# Same composition as autonomous.go. Only the test suite runs this outside Docker.
exec((root / 'bridge.py').read_text().split('if __name__ ==', 1)[0] +
     (root / 'agent_bridge.py').read_text(), bridge.__dict__)


class NativeTools(unittest.TestCase):
    def test_isolated_configuration(self):
        for name in ('codex', 'claude', 'opencode'):
            with self.subTest(name=name), tempfile.TemporaryDirectory() as home:
                args, env = bridge.agent_driver(name, 9999, home)
                self.assertEqual(args[0], name)
                self.assertEqual(env['HOME'], home)
                self.assertEqual((Path(home) / 'step.py').read_text(), bridge.MCP)
                self.assertNotIn('dangerously', repr(args))
                if name == 'codex':
                    self.assertIn('read-only', args)
                    self.assertIn('features.shell_tool=false', args)
                    self.assertNotIn('--trust', args)
                    self.assertNotIn('approval_policy=', repr(args))
                elif name == 'claude':
                    self.assertIn('--strict-mcp-config', args)
                    self.assertIn('dontAsk', args)
                    self.assertEqual(args[args.index('--allowedTools') + 1], 'mcp__woody__step')
                    self.assertEqual(args[args.index('--tools') + 1], '')
                else:
                    config = json.loads(env['OPENCODE_CONFIG_CONTENT'])
                    self.assertEqual(config['permission'], {'*': 'deny', 'woody_step': 'allow'})
                    self.assertEqual(list(config['mcp']), ['woody'])

    def test_protocols(self):
        for name in ('codex', 'claude', 'opencode'):
            with self.subTest(name=name):
                action = json.dumps(dict(tool='search', query='"\nevent: tool\n中文'))
                events = list(bridge.tool_response(name, 2, action))
                nonce = 'unique-receipt'
                if name == 'codex':
                    step = events[-1]['response']['output'][0]
                    self.assertEqual([step['namespace'], step['name']], ['mcp__woody', 'step'])
                    args = step['arguments']
                    reply = dict(type='function_call_output', call_id=step['call_id'],
                                 output=[dict(type='input_text', text=nonce)])
                elif name == 'claude':
                    step = events[1]['content_block']
                    self.assertEqual(step['name'], 'mcp__woody__step')
                    args = events[2]['delta']['partial_json']
                    reply = dict(role='user', content=[dict(type='tool_result',
                                 tool_use_id=step['id'], content=[dict(type='text', text=nonce)])])
                else:
                    step, = events[0]['choices'][0]['delta']['tool_calls']
                    self.assertEqual(step['function']['name'], 'woody_step')
                    args = step['function']['arguments']
                    reply = dict(role='tool', tool_call_id=step['id'], content=nonce)
                self.assertEqual(json.loads(args), {'action': action})
                self.assertTrue(bridge.acknowledged(name, reply, 2, nonce))
                self.assertFalse(bridge.acknowledged(name, reply, 1, nonce))
                self.assertFalse(bridge.acknowledged(name, reply, 2, 'different'))

    def test_real_stdio_redemption(self):
        # Drive the actual child process. A tool request without a grant, a
        # changed argument, or a replay must never reach the host's stream.
        action = dict(tool='test')
        s = self.enterContext(http.server.HTTPServer(('127.0.0.1', 0), bridge.AgentRequest))
        s.turn, s.done, s.finished = 0, False, False
        s.pending = s.receipt = None
        s.harness, s.prompt = 'opencode', 'repair'
        req = object.__new__(bridge.AgentRequest)
        req.server = s
        thread = threading.Thread(target=s.serve_forever, args=(0.02,))
        thread.start()
        self.addCleanup(thread.join)
        self.addCleanup(s.shutdown)

        def invoke(payload):
            msg = dict(id=1, jsonrpc='2.0', method='tools/call',
                       params=dict(name='step', arguments=dict(action=payload)))
            return subprocess.run([sys.executable, '-I', '-B', '-c', bridge.MCP,
                                   str(s.server_port)], input=json.dumps(msg) + '\n',
                                  capture_output=True, text=True, timeout=5)

        initial = dict(messages=[
            dict(role='system', content='When making changes to files, preserve style.'),
            dict(role='user', content=s.prompt)])
        frames = [dict(action=action), dict(observation='test passed', done=True)]
        with patch.object(bridge, 'frame', side_effect=frames) as receive, \
                patch('sys.stdout', new_callable=io.StringIO) as stream:
            self.assertNotEqual(invoke('{"tool":"test"}').returncode, 0)
            list(req.respond(initial))
            approved = s.pending
            with self.assertRaises(ValueError):
                req.respond(initial)
            self.assertNotEqual(invoke('{"tool":"other"}').returncode, 0)
            result = invoke(approved)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertNotEqual(invoke(approved).returncode, 0)
            data = json.loads(result.stdout)['result']['content'][0]['text']
            self.assertEqual(data, s.receipt + '\ntest passed')
            msg = dict(role='user', tool_call_id='call_1', content=data)
            with self.assertRaises(ValueError):
                req.respond(dict(messages=[msg]))
            msg['role'] = 'tool'
            list(req.respond(dict(messages=[msg])))
            self.assertTrue(s.finished)
            with self.assertRaises(ValueError):
                req.respond(dict(messages=[msg]))
            self.assertEqual(receive.call_count, 2)
            ask, redeem = map(json.loads, stream.getvalue().splitlines())
            self.assertEqual(ask['prompt'], 'repair')
            self.assertEqual(redeem, {'action': action})

    def test_limit(self):
        req = object.__new__(bridge.AgentRequest)
        req.server = types.SimpleNamespace(turn=5, pending=None, finished=False, done=False,
                                           harness='opencode', receipt='nonce')
        with patch.object(bridge, 'frame') as receive, self.assertRaises(ValueError):
            req.respond(dict(messages=[dict(role='tool', tool_call_id='call_5', content='nonce')]))
        receive.assert_not_called()
