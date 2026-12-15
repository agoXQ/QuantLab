"""Build immutable, offline QuantLab skill packages using the Python standard library."""
import argparse
import hashlib
import io
import json
import re
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent
TOOLS = json.loads((ROOT.parent / 'app/mcp/contracts/catalog.json').read_text())['tools']
VERSION = r'\d+\.\d+\.\d+(?:-rc\.\d+)?'
SECRET = re.compile(r'(?i)bearer\s+\S+|-----BEGIN .*PRIVATE KEY|[\w.+-]+@[\w.-]+\.\w+|'
                    r'(?:password|api[_-]?key|secret|token|user_id)["\s]*[:=]\s*\S+|'
                    r'sk-[a-zA-Z0-9_-]{16,}|<script|javascript:|/Users/|/home/')
FILES = {'SKILL.md', 'examples.md', 'examples/window.md', 'references/validation.md'}


def validate(name, text):
    if name not in FILES or SECRET.search(text):
        raise ValueError(f'Unsafe file or content in {name}')
    for ref in re.findall(r'\]\(([^)]*)\)', text):
        if ref not in FILES:
            raise ValueError(f'Unsafe reference in {name}')


def package(folder, version):
    if folder.is_symlink() or not re.fullmatch(r'quantlab-[a-z-]+', folder.name):
        raise ValueError(folder)
    docs = {}
    for path in sorted(folder.rglob('*')):
        if path.is_symlink():
            raise ValueError(path)
        if path.is_dir() or path == folder / 'evaluation.json':
            continue
        name = path.relative_to(folder).as_posix()
        text = path.read_text(encoding='utf-8')
        validate(name, text)
        docs[name] = text
    spec = json.loads((folder / 'evaluation.json').read_text())
    if spec['name'] != folder.name or not docs['SKILL.md'].startswith('---\nname: '+folder.name+'\n'):
        raise ValueError(folder)
    if not any(n.startswith('examples') for n in docs):
        raise ValueError('Missing examples')
    body = '\n'.join(docs.values())
    tools = sorted(set(spec['required_tools']) | {t for t in TOOLS if re.search(r'\b'+t+r'\b', body)})
    permissions = {t: TOOLS[t]['scopes'] for t in tools}
    matrix = '\n'.join('- '+t+'  '+('、'.join(s) or '按当前授权查询') for t, s in permissions.items())
    docs['INSTALL.md'] = f"""# {folder.name} · {version}

## 兼容与权限
最低契约 1.0，环境 tdx_daily_v1。先检查 capabilities 和资料版本。按需授权，缺工具仅完成可验证步骤，缺写入或计算能力保留草稿。真实客户端与模型组合尚待验证。
{matrix}

## 安装与维护
1. 对照同版本 SHA256SUMS 校验 ZIP，在空目录解压。只安装所需的 quantlab-* 目录，不执行脚本或填写密钥。
2. 以 Codex 为例，将目录放入项目 .agents/skills/ 下，确保目录内直接包含 SKILL.md。刷新技能列表或重开会话，用目录名明确调用，先要求只列出可用工具和缺失权限。
3. 升级前把现有目录移出扫描路径备份，再整体替换，避免混用版本。回退时恢复备份或重新校验并安装旧包。
4. 卸载只移除该本地目录，云端策略和任务仍保留。需要撤权请另到 QuantLab 的 /settings/mcp 处理。

## 更新记录
{version} 包含本项操作指引、示例和权限清单。以对应版本 manifest.json 为准。
"""
    return {folder.name+'/'+n: text.encode() for n, text in docs.items()}, permissions


def archive(files):
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, 'w') as output:
        for name, data in sorted(files.items()):
            info = zipfile.ZipInfo(name)
            info.create_system = 3
            info.external_attr = 0o100644 << 16
            output.writestr(info, data)
    return buf.getvalue()


def encode(value):
    return (json.dumps(value, ensure_ascii=False, sort_keys=True, indent=2)+'\n').encode()


def build(version, base):
    if not re.fullmatch(VERSION, version):
        raise ValueError('Invalid tag')
    files, bundle, packages = {}, {}, []

    def add(name, data, permissions):
        filename = 'quantlab-skills.zip' if name == 'all' else name+'.zip'
        files[filename] = archive(data)
        packages.append(dict(name=name, file=filename, tools=permissions,
                             sha256=hashlib.sha256(files[filename]).hexdigest()))

    folders = sorted((ROOT / 'skills').glob('quantlab-*'))
    if len(folders) != 5:
        raise ValueError('Expected five skills')
    for folder in folders:
        data, permissions = package(folder, version)
        bundle.update(data)
        add(folder.name, data, permissions)
    add('all', bundle, {k:v for p in packages for k,v in p['tools'].items()})
    files['manifest.json'] = encode(dict(version=version, packages=packages, contract='1.0',
        profile='tdx_daily_v1', tested_clients=[], changes='私有策略保存优先在客户端对话框确认，不支持时使用网页。拒绝或取消后停止。'))
    files['SHA256SUMS'] = ''.join(hashlib.sha256(data).hexdigest()+'  '+n+'\n'
                                  for n, data in sorted(files.items())).encode()
    folder = base / version
    folder.mkdir(parents=True, exist_ok=True)
    for name, data in files.items():
        dest = folder / name
        if dest.exists():
            if dest.read_bytes() != data:
                raise ValueError('Version exists with different content. Use a new tag.')
        else:
            dest.write_bytes(data)
    index = base / 'releases.json'
    versions = json.loads(index.read_text())['versions'] if index.exists() else []
    select(index, version, versions)


def select(index, version, versions):
    tmp = index.with_suffix('.json.tmp')
    tmp.write_bytes(encode(dict(current=version, versions=[version]+[v for v in versions if v != version])))
    tmp.replace(index)


def rollback(version, base):
    """Check existing packages in the trusted staging directory, never rebuild them."""
    index = base / 'releases.json'
    versions = json.loads(index.read_text())['versions']
    if not re.fullmatch(VERSION, version) or version not in versions:
        raise ValueError('Unknown release')
    folder = base / version

    def read(filename):
        path = folder / filename
        if folder.is_symlink() or path.is_symlink() or not path.is_file():
            raise ValueError('Missing or linked release file')
        return path.read_bytes()

    metadata = read('manifest.json')
    manifest = json.loads(metadata)
    packages = manifest['packages']
    if manifest['version'] != version or len(packages) != 6:
        raise ValueError('Wrong release or package count')
    digests = {'manifest.json': hashlib.sha256(metadata).hexdigest()}
    for package in packages:
        name = package['name']
        if name != 'all' and not re.fullmatch(r'quantlab-[a-z-]+', name):
            raise ValueError('Invalid skill name')
        filename = 'quantlab-skills.zip' if name == 'all' else name + '.zip'
        if filename != package['file'] or filename in digests:
            raise ValueError('Invalid release contents')
        digest = hashlib.sha256(read(filename)).hexdigest()
        if digest != package['sha256']:
            raise ValueError('Archive checksum mismatch')
        digests[filename] = digest
    checksums = ''.join(digest + '  ' + name + '\n' for name, digest in sorted(digests.items()))
    if not any(p['name'] == 'all' for p in packages) or read('SHA256SUMS') != checksums.encode():
        raise ValueError('Release checksum mismatch')
    select(index, version, versions)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--rollback', action='store_true', help='select a verified existing release')
    parser.add_argument('version')
    parser.add_argument('directory', type=Path)
    args = parser.parse_args()
    action = rollback if args.rollback else build
    action(args.version.removeprefix('skills-v'), args.directory)
