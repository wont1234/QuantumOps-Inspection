"""仅适用于首页切换和新增哈希资源的前端补丁。传入旧、新静态目录和输出包路径。"""
import argparse
from pathlib import Path
import tarfile
import tempfile

from build import digest


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for arg in ('old', 'new', 'output'):
        parser.add_argument(arg, type=Path)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as tmp:
        folder = Path(tmp)
        script = Path(__file__).with_name('update_web.sh')
        (folder / 'update.sh').write_bytes(script.read_text('utf-8').encode())
        for version, root in [('old', args.old), ('new', args.new)]:
            (folder / version).mkdir()
            (folder / version / 'index.html').write_bytes((root / 'index.html').read_bytes())
        if digest(folder / 'old/index.html') == digest(folder / 'new/index.html'):
            raise ValueError('首页未变化')
        retained, added = [], []
        for file in sorted(args.new.rglob('*')):
            rel = file.relative_to(args.new)
            if not file.is_file() or rel.parts[0] == 'uploads' or file.name.startswith('._'):
                continue
            name = rel.as_posix()
            if name == 'index.html':
                continue
            if any(c in name for c in '\r\n\\') or name.startswith('-'):
                raise ValueError(name)
            entry = f'{digest(file)}  {name}\n'
            if (args.old / rel).is_file():
                if digest(args.old / rel) != digest(file):
                    raise ValueError(f'无法安全覆盖同名资源 {name}')
                retained.append(entry)
            else:
                if rel.parent != Path('assets'):
                    raise ValueError(name)
                added.append(entry)
                dest = folder / 'new' / rel
                dest.parent.mkdir(exist_ok=True)
                dest.write_bytes(file.read_bytes())
        for name, lines in [('retained', retained), ('added', added)]:
            (folder / (name + '.sha256')).write_bytes(''.join(lines).encode())
        (folder / 'package.sha256').write_bytes(''.join(
            f'{digest(f)}  {f.relative_to(folder).as_posix()}\n'
            for f in sorted(folder.rglob('*')) if f.is_file()).encode())
        with tarfile.open(args.output, 'w:gz') as archive:
            archive.add(folder, arcname='web-delta')


if __name__ == '__main__':
    main()
