from pathlib import Path

p = Path('tools/i18n-index-codemod.py')
text = p.read_text(encoding='utf-8')
start = text.index('def is_english(value):')
end = text.index('\n\ndef ancestor_marked', start)
new = '''def is_english(value):
    text = htmllib.unescape(value)
    text = re.sub(r'\\s+', ' ', text).strip()
    if len(text) < 2 or not re.search(r'[A-Za-z]{2,}', text):
        return False
    if text in brands or text in demo_values:
        return False
    if '@' in text or 'http' in text or 'www.' in text:
        return False
    if 'Avery' in text:
        return False
    if re.match(r'^\\d+(?:\\.\\d+)?\\s*(?:B|KB|MB|GB|TB)(?![A-Za-z])', text):
        return False
    if re.match(r'^[a-z]+:[^\\s]', text):
        return False
    if re.fullmatch(r'[A-Z0-9 _./:+-]+', text):
        return False
    if re.fullmatch(r'[\\d\\s.,:%+–—·/|-]+', text):
        return False
    if re.search(r'[{}=<>]|var\\(--|@media|(?:^|[^A-Za-z])px(?:[^A-Za-z]|$)', text):
        return False
    words = re.findall(r"[A-Za-z][A-Za-z'’\\-]*", text)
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
        if not (word[0].isupper() or len(word) >= 4):
            return False
    if len(words) > 1 and max(len(word) for word in words) < 3:
        return False
    return True'''
p.write_text(text[:start] + new + text[end:], encoding='utf-8')
print('filter updated')
