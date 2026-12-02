import json
import collections
from pathlib import Path

source = json.loads(Path('backend/internal/i18n/catalogs/en.json').read_text(encoding='utf-8'))
keys = {k: v for k, v in source.items() if k.startswith('server.upload.')}
for path in Path('backend/internal/i18n/catalogs').glob('*.json'):
    if path.name == 'en.json':
        continue
    data = json.loads(path.read_text(encoding='utf-8'), object_pairs_hook=collections.OrderedDict)
    for key, value in keys.items():
        data.setdefault(key, value)
    path.write_text(json.dumps(data, ensure_ascii=False, indent=2) + '\n', encoding='utf-8', newline='\n')
    print(path.name, len(data))
