"""Windows 开发机打包。输入两个 release-pack 目录或包含该目录的 ZIP。"""
import argparse
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import tarfile
import tempfile
import zipfile


def release(path, folder):
    if path.is_file():
        with zipfile.ZipFile(path) as z:
            z.extractall(folder)
        path = folder
    if (path / 'release-pack').is_dir():
        path /= 'release-pack'
    if not (path / 'web-dist/index.html').is_file():
        raise ValueError(f'缺少 web-dist/index.html: {path}')
    with (path / 'opshub').open('rb') as f:
        header = f.read(20)
        if header[:6] != b'\x7fELF\x02\x01' or header[18:] != b'\xb7\x00':
            raise ValueError(f'需要 Linux ARM64 后端: {path}')
    return path


def digest(path):
    h = hashlib.sha256()
    with path.open('rb') as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b''):
            h.update(chunk)
    return h.hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('old', type=Path)
    parser.add_argument('new', type=Path)
    parser.add_argument('output', type=Path)
    args = parser.parse_args()
    here = Path(__file__).resolve().parent
    with tempfile.TemporaryDirectory() as tmp:
        work = Path(tmp)
        old = release(args.old, work / 'old')
        new = release(args.new, work / 'new')
        pack = work / 'delta'
        pack.mkdir()
        tool = work / ('delta.exe' if os.name == 'nt' else 'delta')
        env = os.environ.copy()
        env.pop('GOOS', None)
        env.pop('GOARCH', None)
        cmd = ['go', 'build', '-trimpath', '-ldflags=-s -w', '-o']
        subprocess.run(cmd + [tool, '.'], cwd=here, env=env, check=True)
        subprocess.run(cmd + [pack / 'restore', '.'], cwd=here, check=True,
                       env=dict(env, GOOS='linux', GOARCH='arm64', CGO_ENABLED='0'))
        backend = old / 'opshub'
        target = new / 'opshub'
        patch = pack / 'backend.diff'
        subprocess.run([tool, 'make', backend, target, patch], check=True)
        subprocess.run([tool, 'apply', backend, patch, work / 'verify'], check=True)
        if digest(work / 'verify') != digest(target):
            raise ValueError('后端还原校验失败')

        def write(name, content):
            (pack / name).write_bytes(content.encode('utf-8'))

        write('base.sha256', digest(backend) + '  opshub\n')
        write('target.sha256', digest(target) + '  opshub\n')
        write('index.sha256', digest(old / 'web-dist/index.html') + '  index.html\n')
        changed, retained = [], []
        for file in sorted((new / 'web-dist').rglob('*')):
            rel = file.relative_to(new / 'web-dist')
            if not file.is_file() or rel.parts[0] == 'uploads' or file.name.startswith('._'):
                continue
            name = rel.as_posix()
            if any(c in name for c in '\r\n\\') or name.startswith('-'):
                raise ValueError(name)
            original = old / 'web-dist' / rel
            if original.is_file() and digest(original) == digest(file):
                retained.append(f'{digest(file)}  {name}\n')
                continue
            dest = pack / 'web' / rel
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(file, dest)
            changed.append(name)
        # 最后切换首页，保留旧的带哈希资源供已打开的浏览器使用。
        changed.sort(key=lambda name: name == 'index.html')
        write('changed', ''.join(name + '\n' for name in changed))
        write('retained.sha256', ''.join(retained))
        write('update.sh', (here / 'update.sh').read_text(encoding='utf-8'))
        write('package.sha256', ''.join(f'{digest(f)}  {f.relative_to(pack).as_posix()}\n'
              for f in sorted(pack.rglob('*')) if f.is_file()))
        output = work / 'package.tar.gz'
        with tarfile.open(output, 'w:gz', format=tarfile.GNU_FORMAT, compresslevel=6) as archive:
            archive.add(pack, arcname='delta')
        with args.output.open('xb') as dest, output.open('rb') as src:
            shutil.copyfileobj(src, dest)
        print(f'前端变化 {len(changed)} 个文件，差分包 {output.stat().st_size:,} 字节')
        print('SHA256', digest(args.output))


if __name__ == '__main__':
    main()
