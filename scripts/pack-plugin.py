"""Packs build/marketplace's plugin into a zip for uploading to an organization."""
import os
import zipfile

os.chdir(os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
root, out = "build/marketplace/plugins/session-migrator", "build/session-migrator-plugin.zip"
with zipfile.ZipFile(out, "w", zipfile.ZIP_DEFLATED) as z:
    for folder, _, files in os.walk(root):
        for name in sorted(files):
            path = os.path.join(folder, name)
            rel = os.path.relpath(path, root).replace(os.sep, "/")
            info = zipfile.ZipInfo(rel, (2026, 1, 1, 0, 0, 0))
            info.create_system = 3  # Unix, so that macOS keeps the programs executable
            info.compress_type = zipfile.ZIP_DEFLATED
            info.external_attr = (0o100755 if rel.startswith("tools/") else 0o100644) << 16
            with open(path, "rb") as f:
                z.writestr(info, f.read())
print(out)
