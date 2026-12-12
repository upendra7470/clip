import io
import json
import tempfile
import unittest
from pathlib import Path
from threading import Event
from unittest.mock import patch, MagicMock
from clipocr import ai, ai_settings


class StreamTests(unittest.TestCase):
    def stream(self, lines, provider='ollama', cancel=None):
        response = MagicMock()
        response.__enter__.return_value.readline.side_effect = iter(lines)
        tokens = []
        with patch('clipocr.ai.urllib.request.build_opener') as opener:
            opener.return_value.open.return_value = response
            result = ai.ask(
                [('x', 'Friday')],
                'When?',
                provider=provider,
                model='m',
                url='http://localhost:11434'
                if provider == 'ollama'
                else 'https://example.com/v1',
                api_key='key',
                on_token=tokens.append,
                cancel=cancel,
            )
        return result, tokens

    def test_ollama_stream(self):
        lines = [
            json.dumps({'message': {'content': 'Fri'}, 'done': False}).encode() + b'\n',
            json.dumps({'message': {'content': 'day'}, 'done': True}).encode() + b'\n',
        ]
        result, tokens = self.stream(lines)
        self.assertEqual(result['answer'], 'Friday')
        self.assertEqual(tokens, ['Fri', 'day'])

    def test_sse_stream(self):
        result, _ = self.stream(
            [
                b'data: {"choices":[{"delta":{"content":"Friday"},"finish_reason":null}]}\n',
                b'data: [DONE]\n',
            ],
            'compatible',
        )
        self.assertEqual(result['answer'], 'Friday')

    def test_cancel_before_network(self):
        event = Event()
        event.set()
        with self.assertRaisesRegex(ValueError, 'cancelled'):
            self.stream([], cancel=event)

    def test_truncated_stream_rejected(self):
        with self.assertRaisesRegex(ValueError, 'before completion'):
            self.stream([b''])

    def test_settings_round_trip_without_secret(self):
        with (
            tempfile.TemporaryDirectory() as tmp,
            patch('clipocr.ai_settings.config_dir', return_value=Path(tmp)),
        ):
            data = dict(ai_settings.DEFAULTS, model='local')
            ai_settings.save(data)
            self.assertEqual(ai_settings.load(), data)
            with self.assertRaises(ValueError):
                ai_settings.save(dict(data, api_key='do not store'))
