#!/usr/bin/env python3
"""Generate server-local production config without committing secrets."""
import argparse
import json
import os
from pathlib import Path
import secrets
import yaml

SERVICES = ('market', 'formula', 'strategy', 'backtest', 'training', 'ranking',
            'portfolio', 'community', 'billing', 'user', 'notification', 'gateway')


def write_private(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(fd, 'w') as out:
        out.write(text)
    path.chmod(0o600)


def configure(root):
    secret_path = root / 'production-secrets.json'
    if secret_path.exists():
        values = json.loads(secret_path.read_text())
    else:
        values = {k: secrets.token_hex(32) for k in ('postgres', 'redis', 'jwt')}
        write_private(secret_path, json.dumps(values) + '\n')
    for key in ('postgres', 'redis', 'jwt'):
        if len(values.get(key, '')) < 32 or not all(c in '0123456789abcdef' for c in values[key]):
            raise ValueError('invalid production secret: ' + key)
    configs = root / 'config'
    configs.mkdir(exist_ok=True)
    for service in SERVICES:
        data = yaml.safe_load((root / 'app' / service / 'etc' / (service + '.yaml')).read_text())
        if 'ListenOn' in data:
            data['ListenOn'] = '127.0.0.1:' + data['ListenOn'].rsplit(':', 1)[1]
            data['Mode'] = 'pro'
            data['Log'] = {'ServiceName': service, 'Mode': 'console', 'Level': 'error'}
        for section in ('Postgres', 'TrainingPostgres', 'MarketData'):
            block = data.get(section, {})
            if block.get('DSN'):
                # Templates contain development credentials only; the replacement
                # is deliberately strict to prevent silently keeping an old DSN.
                if 'quantlab_dev@localhost:5432/' not in block['DSN']:
                    raise ValueError('unexpected DSN template: ' + service + '/' + section)
                block['DSN'] = block['DSN'].replace('quantlab_dev@localhost', values['postgres'] + '@127.0.0.1')
                if section != 'Postgres' or service != 'formula':
                    block['MaxOpenConns'], block['MaxIdleConns'] = 4, 1
                if section == 'Postgres':
                    block['AutoMigrate'] = True
            if 'Adjustment' in block:
                block['Adjustment'] = 'none'
        if 'RedisCache' in data:
            data['RedisCache']['Host'] = '127.0.0.1'
            data['RedisCache']['Pass'] = values['redis']
        if 'Kafka' in data:
            data['Kafka']['Brokers'] = []
        for key, block in data.items():
            if key.endswith('Sync') and isinstance(block, dict):
                block['Enabled'], block['Brokers'] = False, []
        if 'Token' in data:
            data['Token']['Keys'] = [{'ID': 'k1', 'Secret': values['jwt']}]
        if service == 'backtest':
            formula = data.get('Formula', {})
            library_dsn = formula.get('LibraryDSN')
            if library_dsn:
                if 'quantlab_dev@localhost:5432/' not in library_dsn:
                    raise ValueError('unexpected DSN template: backtest/Formula/LibraryDSN')
                formula['LibraryDSN'] = library_dsn.replace('quantlab_dev@localhost', values['postgres'] + '@127.0.0.1')
            data['Queue']['Workers'] = 1
            data['Queue']['Buffer'] = 16
        write_private(configs / (service + '.yaml'), yaml.safe_dump(data, allow_unicode=True, sort_keys=False))
    write_private(root / 'production.env', 'POSTGRES_PASSWORD=' + values['postgres'] + '\nREDIS_PASSWORD=' + values['redis'] + '\n')
    # Keep a previous token if an update package does not contain a replacement.
    token_file = root / '.token.env'
    env_file = root / '.env'
    token_text = token_file.read_text() if token_file.exists() else (env_file.read_text() if env_file.exists() else '')
    token_lines = [line for line in token_text.splitlines() if line.startswith('TUSHARE_TOKEN=')]
    if not token_lines:
        raise ValueError('TUSHARE_TOKEN missing from release and installed environment')
    write_private(env_file, token_lines[0] + '\nGIN_MODE=release\n')
    token_file.unlink(missing_ok=True)
    sync_env = root / 'market-sync.env'
    # Preserve history start and counters/limits explicitly selected by operator.
    if not sync_env.exists():
        write_private(sync_env, 'MARKET_SYNC_START=2023-01-01\nMARKET_SYNC_REQUEST_INTERVAL=2s\nMARKET_SYNC_DAILY_REQUEST_BUDGET=7800\n')
    existing = [line for line in sync_env.read_text().splitlines()
                if not line.startswith(('MARKET_SYNC_DSN=', 'MARKET_SYNC_MASTER_INTERVAL='))]
    for key, default in [('MARKET_SYNC_REQUEST_INTERVAL', '2s'), ('MARKET_SYNC_DAILY_REQUEST_BUDGET', '7800')]:
        if not any(line.startswith(key + '=') for line in existing):
            existing.append(key + '=' + default)
    dsn = 'postgres://quantlab:' + values['postgres'] + '@127.0.0.1:5432/quantlab_market_data?sslmode=disable'
    write_private(sync_env, '\n'.join(existing) + '\nMARKET_SYNC_DSN=' + dsn + '\n')


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--root', type=Path, default=Path('/opt/quantlab'))
    configure(parser.parse_args().root)
