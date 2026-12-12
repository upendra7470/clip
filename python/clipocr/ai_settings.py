"""Non-secret provider preferences; API keys remain in the environment."""

from .library import config_dir, read_json
from .reports import write_output, json_output
from .ai import endpoint

DEFAULTS = {'provider': 'ollama', 'url': 'http://127.0.0.1:11434', 'model': ''}


def load():
    path = config_dir() / 'ai-settings.json'
    if not path.exists():
        return DEFAULTS.copy()
    data = read_json(path, 8192)
    validate(data)
    return data


def validate(data):
    if (
        not isinstance(data, dict)
        or set(data) != set(DEFAULTS)
        or not all(isinstance(v, str) for v in data.values())
    ):
        raise ValueError('Invalid AI settings file.')
    endpoint(data['provider'], data['url'])
    if len(data['model']) > 200:
        raise ValueError('Model name is too long.')


def save(data):
    validate(data)
    write_output(config_dir() / 'ai-settings.json', json_output(data))
