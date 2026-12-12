import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from unittest.mock import patch
from clipocr import ai


class Handler(BaseHTTPRequestHandler):
    body = None

    def do_POST(self):
        Handler.body = json.loads(self.rfile.read(int(self.headers['Content-Length'])))
        body = json.dumps(
            {'message': {'content': 'Payment is due Friday [S1].'}}
        ).encode()
        self.send_response(200)
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


class AITests(unittest.TestCase):
    def setUp(self):
        self.server = ThreadingHTTPServer(('127.0.0.1', 0), Handler)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()
        self.addCleanup(self.server.server_close)
        self.addCleanup(self.thread.join)
        self.addCleanup(self.server.shutdown)
        self.url = f'http://127.0.0.1:{self.server.server_port}'

    def test_local_request_and_source_references(self):
        result = ai.ask(
            [('invoice.txt', 'Header\nPayment is due Friday.')],
            'When is payment due?',
            provider='ollama',
            model='local-model',
            url=self.url,
        )
        self.assertIn('[S1]', result['answer'])
        self.assertEqual(result['sources'][0]['line'], 2)
        self.assertIn('Payment is due Friday.', Handler.body['messages'][0]['content'])
        self.assertFalse(Handler.body['stream'])
        self.assertIn('invoice.txt · extracted line 2', ai.render(result))

    def test_cli_end_to_end(self):
        with tempfile.TemporaryDirectory() as tmp:
            source = Path(tmp) / 'invoice.txt'
            source.write_text('Payment is due Friday.', encoding='utf-8')
            env = dict(
                os.environ,
                PYTHONPATH=str(Path(__file__).resolve().parents[2] / 'python'),
            )
            run = subprocess.run(
                [
                    sys.executable,
                    '-m',
                    'clipocr',
                    '--ai-ask',
                    'When is payment due?',
                    '--ai-model',
                    'local-model',
                    '--ai-url',
                    self.url,
                    '--stdout',
                    '--format',
                    'json',
                    str(source),
                ],
                env=env,
                capture_output=True,
                text=True,
            )
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertEqual(
                json.loads(run.stdout)['sources'][0]['source'], str(source)
            )

    def test_endpoint_rejects_insecure_cloud_and_nonlocal_ollama(self):
        for provider, url in [
            ('ollama', 'http://example.com'),
            ('compatible', 'http://example.com'),
            ('compatible', 'https://user:secret@example.com/v1'),
        ]:
            with self.subTest(url=url), self.assertRaises(ValueError):
                ai.endpoint(provider, url)
        self.assertEqual(
            ai.endpoint('compatible', 'https://example.com/v1'),
            'https://example.com/v1/chat/completions',
        )

    def test_bounded_passages_and_empty_text(self):
        result = ai.passages(
            [('x', '\n'.join('line %s' % i for i in range(30)))], 'summarize'
        )
        self.assertEqual(len(result), ai.MAX_PASSAGES)
        with self.assertRaises(ValueError):
            ai.ask(
                [('empty', '')], 'question', provider='ollama', model='x', url=self.url
            )

    def test_provider_failure_is_reported_without_response_secrets(self):
        with patch('clipocr.ai.urllib.request.build_opener') as opener:
            opener.return_value.open.side_effect = OSError('secret token')
            with self.assertRaises(ValueError) as caught:
                ai.ask(
                    [('x', 'some text')],
                    'question',
                    provider='ollama',
                    model='x',
                    url=self.url,
                )
            self.assertNotIn('secret token', str(caught.exception))

    def test_compatible_response_and_key(self):
        response = unittest.mock.MagicMock()
        response.__enter__.return_value.read.return_value = json.dumps(
            {'choices': [{'message': {'content': 'Answer [S1]'}}]}
        ).encode()
        with patch('clipocr.ai.urllib.request.build_opener') as opener:
            opener.return_value.open.return_value = response
            result = ai.ask(
                [('x', 'some text')],
                'question',
                provider='compatible',
                model='m',
                url='https://example.com/v1',
                api_key='private',
            )
            self.assertEqual(result['answer'], 'Answer [S1]')
            request = opener.return_value.open.call_args.args[0]
            self.assertEqual(request.get_header('Authorization'), 'Bearer private')


class EditorAITests(unittest.TestCase):
    def test_opens_document_chat(self):
        from unittest.mock import Mock, patch
        from clipocr.editor.window import Editor

        editor = Mock()
        editor.busy = False
        with patch('clipocr.editor.chat.ChatWindow') as dialog:
            Editor.ask_ai(editor)
            dialog.assert_called_once_with(editor)
            editor.capture.assert_called_once()
