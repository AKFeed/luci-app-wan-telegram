"""Sign the exact manifest bytes after the build and check every local asset."""
import base64
import hashlib
import json
import os
from pathlib import Path
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

root = Path(__file__).resolve().parents[1]
dist = root / 'dist'
raw = (dist / 'manifest.json').read_bytes()
m = json.loads(raw)
key = Ed25519PrivateKey.from_private_bytes(base64.b64decode(os.environ.pop('WAN_TELEGRAM_RELEASE_KEY'), validate=True))
pub = key.public_key().public_bytes(serialization.Encoding.Raw, serialization.PublicFormat.Raw)
if pub.hex() != (root / 'src/release.pub').read_text().strip():
    raise SystemExit('Signing key mismatch')
if m['version'] != (root / 'src/VERSION').read_text().strip() or m['repo'] != 'AKFeed/luci-app-wan-telegram':
    raise SystemExit('Release metadata mismatch')
if m['arch'] != 'aarch64_cortex-a53' or set(m['packages']) != {'luci-app-wan-telegram', 'wan-telegram-vpn'}:
    raise SystemExit('Unexpected target')
if len(raw)>16384 or set(m['targets'])!={'ipk','apk'} or m['targets']['ipk'][m['arch']]!=m['packages']:
    raise SystemExit('Missing target or incompatible legacy manifest')
expected=set()
for fmt,targets in m['targets'].items():
    if len(targets)!=17 or targets.keys()!=m['targets']['ipk'].keys():
        raise SystemExit('Incomplete platform matrix')
    for arch,packages in targets.items():
        if packages.keys()!=m['packages'].keys():
            raise SystemExit('Missing package')
        for name,meta in packages.items():
            path=dist/f"{name}_{m['version']}_{arch}.{fmt}"
            expected.add(path)
            b=path.read_bytes()
            if len(b)!=meta['bytes'] or hashlib.sha256(b).hexdigest()!=meta['sha256']:
                raise SystemExit('Unexpected build output')
if expected!=set(dist.glob("*.ipk"))|set(dist.glob("*.apk")):
    raise SystemExit('Unexpected package files')
signature = key.sign(raw)
key.public_key().verify(signature, raw)
(dist / 'manifest.sig').write_bytes(signature)
# OpenWrt's verifier reads a two-byte algorithm field and an eight-byte key ID.
envelope = b'Ed' + pub[:8]
if base64.b64encode(envelope + pub) not in (root / 'install.sh').read_bytes():
    raise SystemExit('Installer public key mismatch')
(dist / 'manifest.usig').write_bytes(
    b'untrusted comment: WAN Pulse release\n' + base64.b64encode(envelope + signature) + b'\n')
