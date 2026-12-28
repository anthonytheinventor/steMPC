"""Put LICENSE at the top level of a release zip, and in its SHA256SUMS. Open MPC's release.py only packs the plugin folder.

usage: python tools/zip_license.py dist/steMPC-<version>-mpc-aarch64.zip
"""
import hashlib
import os
import sys
import zipfile

path = sys.argv[1]
text = open("LICENSE", "rb").read()
with zipfile.ZipFile(path) as z:
    files = [(i, z.read(i)) for i in z.infolist()]
root = files[0][0].filename.split("/")[0]
sums = next(i for i, _ in files if i.filename == root + "/SHA256SUMS")
assert root + "/LICENSE" not in [i.filename for i, _ in files], "already there"
new = zipfile.ZipInfo(root + "/LICENSE", sums.date_time)  # the same date as the rest: a rebuild gives the same zip
new.external_attr, new.create_system, new.compress_type = sums.external_attr, sums.create_system, sums.compress_type
with zipfile.ZipFile(path + ".new", "w", zipfile.ZIP_DEFLATED) as z:
    for i, data in files:
        if i is sums:
            data += b"%s  LICENSE\n" % hashlib.sha256(text).hexdigest().encode()
        z.writestr(i, data)
    z.writestr(new, text)
os.replace(path + ".new", path)
