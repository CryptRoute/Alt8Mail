import json
import collections
from pathlib import Path

# Client script labels come from body data attributes rendered by the server.
p = Path('public/upload-mobile.js')
s = p.read_text(encoding='utf-8')
pairs = [
    ('left.textContent = "Waiting";', 'left.textContent = document.body.dataset.waiting || "";'),
    ('ui.left.textContent = "Uploading";', 'ui.left.textContent = document.body.dataset.uploading || "";'),
    ('ui.left.textContent = "Uploaded";', 'ui.left.textContent = document.body.dataset.uploaded || "";'),
    ('reject(new Error(payload.error && payload.error.message || "Upload failed"));',
     'reject(new Error(payload.error && payload.error.message || document.body.dataset.failed || ""));'),
    ('xhr.onerror = () => reject(new Error("Network error"));',
     'xhr.onerror = () => reject(new Error(document.body.dataset.network || ""));'),
    ('ui.left.textContent = error.message || "Upload failed";',
     'ui.left.textContent = error.message || document.body.dataset.failed || "";'),
]
for old, new in pairs:
    if s.count(old) != 1:
        raise SystemExit(f"COUNT {s.count(old)}: {old[:80]!r}")
    s = s.replace(old, new)
p.write_text(s, encoding='utf-8')
print('upload-mobile ok')

catalog = Path('backend/internal/i18n/catalogs/en.json')
c = json.loads(catalog.read_text(encoding='utf-8'), object_pairs_hook=collections.OrderedDict)
c.update({
    'server.upload.title': 'Upload to {tenant}',
    'server.upload.secure': 'Secure mobile upload',
    'server.upload.sessionClosed': 'Session closed',
    'server.upload.expiredTitle': 'This upload link has expired',
    'server.upload.expiredBody': 'Ask the person who shared it to open Cabinet → Upload and generate a new QR code.',
    'server.upload.authenticated': 'Authenticated upload · {expiry}',
    'server.upload.sendFiles': "Send files to {owner}'s Cabinet",
    'server.upload.lead': 'Choose photos, documents or any file from this device. Keep this page open while the files upload.',
    'server.upload.tap': 'Tap to choose files',
    'server.upload.drag': 'or drag and drop them here · up to {max} each',
    'server.upload.foot': 'Uploads are private to the Cabinet and expire with this session. The desktop upload window shows progress in real time. If you need more time, extend the session from that window.',
    'server.upload.uploaded': 'Uploaded',
    'server.upload.failed': 'Upload failed',
    'server.upload.network': 'Network error',
    'server.upload.waiting': 'Waiting',
    'server.upload.uploading': 'Uploading',
    'server.upload.expires': 'expires {time}',
    'server.upload.ownerFallback': 'your workspace',
})
catalog.write_text(json.dumps(c, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
print('server catalog keys', len(c))
