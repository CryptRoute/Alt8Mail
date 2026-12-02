"""Annotate public/index.html with data-i18n markers for every visible
English text node and visible attribute, preserving source formatting."""
import html as htmllib
import json
import re
from pathlib import Path

root = Path(__file__).resolve().parent.parent
target = root / 'public' / 'index.html'
write = '--write' in __import__('sys').argv
source = target.read_text(encoding='utf-8')
english_map = json.loads((root / 'locales' / 'en.json').read_text(encoding='utf-8'))
by_value = {}
for key, value in english_map.items():
    if isinstance(value, str):
        by_value.setdefault(value, key)

brands = {
    'Alt8Mail', 'Alt8Mail Office', 'A8M', 'Gmail', 'Outlook', 'Hotmail', 'Yahoo Mail',
    'iCloud Mail', 'AOL Mail', 'Zoho Mail', 'Yandex Mail', 'Fastmail', 'Mail.com',
    'Google', 'Microsoft', 'Apple', 'Windows', 'Android', 'TLS', 'SSO', 'SAML',
    'DMARC', 'SPF', 'DKIM', 'FIDO2', 'TOTP', 'IMAP', 'SMTP', 'PDF', 'PNG', 'CSV',
    'API', 'URL', 'AI', 'MFA', 'WebAuthn', 'OAuth',
}
demo_values = {'Avery Chen', 'avery.chen@a8m.example', 'avery.chen@a8m.test', 'AC'}
void_tags = {
    'area', 'base', 'br', 'col', 'embed', 'hr', 'img', 'input', 'link', 'meta',
    'param', 'source', 'track', 'wbr',
}
skip_text_parents = {'script', 'style'}


def slug(text):
    value = re.sub(r'[^a-z0-9]+', '-', text.lower()).strip('-')
    return (value[:44] or 'text')


def is_english(value):
    text = htmllib.unescape(value)
    text = re.sub(r'\s+', ' ', text).strip()
    if len(text) < 2 or not re.search(r'[A-Za-z]{2,}', text):
        return False
    if text in brands or text in demo_values:
        return False
    if '@' in text or 'http' in text or 'www.' in text:
        return False
    if text.strip('()') in {'OK', 'to', 'or', 'not'}:
        return True
    if 'Avery' in text:
        return False
    if '_a8m' in text:
        return False
    if text in {'Français', 'Español', 'Português (Brasil)', 'Microsoft 365 / Outlook',
                'Google · iOS & Android', 'Microsoft · iOS & Android', 'Twilio · iOS & Android',
                'Word · .docx', 'Excel · .xlsx', 'PowerPoint · .pptx'}:
        return False
    if re.match(r'^(?:Ctrl|⌘|Esc|Tab|Enter|Shift|Alt)\b', text):
        return False
    if re.fullmatch(r'[A-Za-z]+:', text):
        return False
    if re.fullmatch(r'\d{1,2} [A-Z][a-z]{2} \d{4}', text) or re.fullmatch(r'[A-Z][a-z]{2} \d{1,2}, \d{4}', text):
        return False
    if re.match(r'^[01] (?:selected|events|files|items|results|messages|unread)$', text):
        return False
    if re.fullmatch(r'\d+(?:\.\d+)?\s*(?:B|KB|MB|GB|TB)', text):
        return False
    if re.match(r'^[a-z]+:[^\s]', text):
        return False
    if re.fullmatch(r'[A-Z0-9 _./:+-]+', text):
        return False
    if re.fullmatch(r'[\d\s.,:%+–—·/|-]+', text):
        return False
    if re.search(r'[{}=<>]|var\(--|@media|(?:^|[^A-Za-z])px(?:[^A-Za-z]|$)', text):
        return False
    words = re.findall(r"[A-Za-z][A-Za-z'’\-]*", text)
    words = [word for word in words if len(word) >= 2]
    if not words:
        return False
    technical = {'true', 'false', 'none', 'auto', 'email', 'password', 'search', 'text',
                 'button', 'submit', 'hidden', 'block', 'flex', 'grid', 'content', 'type',
                 'value', 'name', 'src', 'href', 'alt', 'title', 'role', 'tab', 'menu',
                 'dialog', 'link', 'code', 'pre', 'div', 'span', 'svg', 'path', 'use',
                 'input', 'select', 'option', 'label', 'form', 'html', 'body', 'head',
                 'meta', 'script', 'style', 'px', 'rem', 'url', 'uri', 'api'}
    if len(words) == 1:
        word = words[0]
        if word.lower() in technical:
            return False
        if not (word[0].isupper() or len(word) >= 4 or text[0].isdigit()):
            return False
    if len(words) > 1 and max(len(word) for word in words) < 3:
        return False
    return True

def ancestor_marked(node):
    current = node
    while current and current.get('tag') != '#root':
        if current.get('tag') in ('code', 'pre', 'kbd', 'samp', 'var'):
            return True
        if 'data-i18n=' in current.get('raw', ''):
            return True
        current = current.get('parent')
    return False


tokens = []
pattern = re.compile(
    r'<!--.*?-->|<!DOCTYPE[^>]*>|<script\b[^>]*>.*?</script>|<style\b[^>]*>.*?</style>|</?[a-zA-Z][^>]*>|[^<]+',
    re.S | re.I,
)
for match in pattern.finditer(source):
    raw = match.group(0)
    start, end = match.span()
    if raw.startswith('<!--') or raw.startswith('<!DOCTYPE'):
        tokens.append({'type': 'ignore', 'start': start, 'end': end})
    elif re.match(r'<script\b', raw, re.I):
        tokens.append({'type': 'raw', 'tag': 'script', 'start': start, 'end': end})
    elif re.match(r'<style\b', raw, re.I):
        tokens.append({'type': 'raw', 'tag': 'style', 'start': start, 'end': end})
    elif raw.startswith('</'):
        tag = re.match(r'</\s*([a-zA-Z][\w:-]*)', raw).group(1).lower()
        tokens.append({'type': 'end', 'tag': tag, 'start': start, 'end': end})
    elif re.match(r'<[a-zA-Z]', raw):
        tag = re.match(r'<\s*([a-zA-Z][\w:-]*)', raw).group(1).lower()
        tokens.append({'type': 'start', 'tag': tag, 'raw': raw, 'self': bool(re.search(r'/\s*>$', raw)), 'start': start, 'end': end})
    else:
        tokens.append({'type': 'text', 'text': raw, 'start': start, 'end': end})

stack = []
root_node = {'tag': '#root', 'children': 0, 'texts': [], 'start': 0, 'end': len(source)}
stack.append(root_node)
for token in tokens:
    if token['type'] == 'start':
        node = {'tag': token['tag'], 'start': token['start'], 'end': token['end'], 'raw': token['raw'],
                'children': 0, 'texts': [], 'parent': stack[-1], 'self': token['self']}
        token['node'] = node
        stack[-1]['children'] += 1
        if not token['self'] and token['tag'] not in void_tags:
            stack.append(node)
        else:
            node['self'] = True
    elif token['type'] == 'end':
        for index in range(len(stack) - 1, 0, -1):
            if stack[index]['tag'] == token['tag']:
                del stack[index:]
                break
        if stack:
            pass
    elif token['type'] == 'text':
        parent = stack[-1]
        if parent.get('tag') in skip_text_parents:
            continue
        token['parent'] = parent
        parent['texts'].append(token)

for token in tokens:
    if token['type'] == 'start':
        node = token['node']
        raw = token['raw']
        additions = []
        existing = raw
        # Attributes.
        for attr, marker in (('placeholder', 'data-i18n-placeholder'), ('title', 'data-i18n-title'),
                             ('aria-label', 'data-i18n-aria-label'), ('alt', 'data-i18n-alt')):
            match = re.search(rf'\b{attr}\s*=\s*"([^"]*)"', raw)
            if not match or f'{marker}=' in raw:
                continue
            value = htmllib.unescape(match.group(1)).strip()
            if is_english(value):
                token.setdefault('attrs', []).append((attr, marker, value))

# Assign keys to leaf texts and attributes; collect wraps for mixed content.
new_keys = {}
counter = 0


def key_for(value, node, kind='text'):
    global counter
    if value in by_value:
        return by_value[value]
    base = f"ui.index.{kind}.{slug(value)}"
    key = base
    while key in new_keys and new_keys[key] != value:
        counter += 1
        key = f"{base}-{counter}"
    new_keys[key] = value
    return key


edits = []
for token in tokens:
    if token['type'] != 'start':
        continue
    node = token['node']
    raw = token['raw']
    tag = token['tag']
    if tag in skip_text_parents:
        continue
    if ancestor_marked(node):
        continue
    additions = []
    if node.get('key') or ('data-i18n=' not in raw and node['children'] == 0 and any(is_english(t['text']) for t in node['texts'])):
        direct = [t for t in node['texts'] if t.get('text') and is_english(t['text'])]
        if node['children'] == 0 and direct and 'data-i18n=' not in raw:
            combined = ''.join(t['text'] for t in node['texts'])
            value = re.sub(r'\s+', ' ', htmllib.unescape(combined)).strip()
            if is_english(value):
                key = key_for(value, node, 'text')
                additions.append(('data-i18n', key))
    for attr, marker, value in token.get('attrs', []):
        key = key_for(value, node, 'attr')
        additions.append((marker, key))
    if additions:
        closing = '/>' if raw.rstrip().endswith('/>') else '>'
        attr_text = ''.join(f' {name}="{key}"' for name, key in additions)
        new_raw = raw.rstrip()[:-len(closing)].rstrip() + attr_text + (' />' if closing == '/>' else '>')
        edits.append((token['start'], token['end'], new_raw))

# Mixed content: wrap direct English text nodes in spans when parent has child elements.
wrap_edits = []
for token in tokens:
    if token['type'] != 'text':
        continue
    parent = token.get('parent')
    if not parent or parent.get('tag') in skip_text_parents:
        continue
    if parent['children'] == 0 or parent.get('tag') in ('option', 'title', 'textarea', 'select'):
        continue
    if 'data-i18n=' in parent.get('raw', '') or ancestor_marked(parent):
        continue
    text = token['text']
    if not is_english(text):
        continue
    value = re.sub(r'\s+', ' ', htmllib.unescape(text)).strip()
    if not is_english(value):
        continue
    key = key_for(value, parent, 'text')
    leading = text[:len(text) - len(text.lstrip())]
    trailing = text[len(text.rstrip()):]
    core = text.strip()
    wrap_edits.append((token['start'], token['end'], f'{leading}<span data-i18n="{key}">{core}</span>{trailing}'))

all_edits = edits + wrap_edits
all_edits.sort(key=lambda item: item[0], reverse=True)
output = source
for start, end, replacement in all_edits:
    output = output[:start] + replacement + output[end:]

report = root / 'artifacts' / 'i18n-index-report.json'
report.write_text(json.dumps({'keys': new_keys, 'edits': len(all_edits)}, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
print(f'index.html: {len(edits)} element/attribute edits, {len(wrap_edits)} wrapped text nodes, {len(new_keys)} new keys')
if write:
    target.write_text(output, encoding='utf-8')
    print('written')
else:
    preview = root / 'artifacts' / 'index-preview.html'
    preview.write_text(output, encoding='utf-8')
    print(f'dry run -> {preview}')
