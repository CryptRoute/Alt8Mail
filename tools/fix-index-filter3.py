from pathlib import Path

p = Path('tools/i18n-index-codemod.py')
text = p.read_text(encoding='utf-8')
needle = "    if 'Avery' in text:\n        return False\n"
addition = '''    if 'Avery' in text:
        return False
    if '_a8m' in text:
        return False
    if text in {'Français', 'Español', 'Português (Brasil)', 'Microsoft 365 / Outlook',
                'Google · iOS & Android', 'Microsoft · iOS & Android', 'Twilio · iOS & Android',
                'Word · .docx', 'Excel · .xlsx', 'PowerPoint · .pptx'}:
        return False
    if re.match(r'^(?:Ctrl|⌘|Esc|Tab|Enter|Shift|Alt)\\b', text):
        return False
    if re.fullmatch(r'[A-Za-z]+:', text):
        return False
    if re.fullmatch(r'\\d{1,2} [A-Z][a-z]{2} \\d{4}', text) or re.fullmatch(r'[A-Z][a-z]{2} \\d{1,2}, \\d{4}', text):
        return False
    if re.match(r'^[01] (?:selected|events|files|items|results|messages|unread)$', text):
        return False
'''
if needle not in text:
    raise SystemExit('needle missing')
text = text.replace(needle, addition, 1)
old = "def ancestor_marked(node):\n    current = node\n    while current and current.get('tag') != '#root':\n        if 'data-i18n=' in current.get('raw', ''):\n            return True"
new = "def ancestor_marked(node):\n    current = node\n    while current and current.get('tag') != '#root':\n        if current.get('tag') in ('code', 'pre', 'kbd', 'samp', 'var'):\n            return True\n        if 'data-i18n=' in current.get('raw', ''):\n            return True"
if old not in text:
    raise SystemExit('ancestor block missing')
text = text.replace(old, new, 1)
p.write_text(text, encoding='utf-8')
print('filter updated')
