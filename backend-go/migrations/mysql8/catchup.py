"""Catch an imported AdX MySQL snapshot up to a consistent live SQLite transaction."""
import graphlib,json,sqlite3,pymysql,sys,re
from pathlib import Path

LIVE='/opt/adx-channel-platform/data/adx-channel.sqlite'
BASE='/root/adx-mysql-setup/rehearsal.sqlite'
J='_adx_cutover_keys'
def q(k):
    assert re.fullmatch(r'\w+',k)
    return chr(96)+k+chr(96)
def qq(cols):
    return ','.join(map(q,cols))

def main():
    mode=sys.argv[1]
    assert mode in ('track','base','tail','finish')
    s=sqlite3.connect(LIVE,timeout=15,isolation_level=None)
    tables=[t for t, in s.execute("select name from sqlite_schema where type='table' and name not like 'sqlite_%'") if t!=J]
    deps={t:{r[2] for r in s.execute(f'pragma foreign_key_list({q(t)})')} for t in tables}
    order=list(graphlib.TopologicalSorter(deps).static_order())
    cols={t:[r[1] for r in s.execute(f'pragma table_info({q(t)})')] for t in tables}
    pk={t:[r[1] for r in sorted(s.execute(f'pragma table_info({q(t)})'),key=lambda r:r[5]) if r[5]] for t in tables}
    assert len(order)==42 and all(pk.values())
    if mode in ('track','finish'):
        s.execute('begin immediate')
        if mode=='track':
            s.execute(f'create table {J}(id INTEGER PRIMARY KEY, t TEXT NOT NULL, k TEXT NOT NULL)')
        for t in tables:
            for op,vars in [('insert',['NEW']),('update',['OLD','NEW']),('delete',['OLD'])]:
                trig=q('_adx_capture_'+t+'_'+op)
                if mode=='finish':
                    s.execute('drop trigger '+trig)
                    continue
                statements=''
                for v in vars:
                    key=','.join(v+'.'+q(k) for k in pk[t])
                    statements+=f"insert into {J}(t,k) values('{t}',json_array({key}));"
                s.execute(f'create trigger {trig} after {op} on {q(t)} begin {statements} end')
        if mode=='finish':s.execute(f'drop table {J}')
        s.commit()
        return
    m=pymysql.connect(read_default_file='/root/adx-mysql-setup/root.cnf',database='adx_platform')
    cur=m.cursor()
    cur.execute('create table if not exists _adx_migration_position(id int primary key, seq bigint not null)')
    cur.execute('select seq from _adx_migration_position where id=1')
    previous=cur.fetchone()
    s.execute('attach database ? as orig',(Path(BASE).as_uri()+'?mode=ro',))
    s.execute('begin')
    seq=s.execute(f'select coalesce(max(id),0) from {J}').fetchone()[0]
    changes={}
    if mode=='base':
        assert previous is None
        for t in tables:
            on=' AND '.join('a.'+q(c)+'=b.'+q(c) for c in pk[t])
            key=','.join('a.'+q(c) for c in pk[t])
            nonkeys=[c for c in cols[t] if c not in pk[t]]
            changed=' OR '.join('a.'+q(c)+' IS NOT b.'+q(c) for c in nonkeys)
            new=s.execute(f"SELECT {key} FROM main.{q(t)} a LEFT JOIN orig.{q(t)} b ON {on} WHERE b.{q(pk[t][0])} IS NULL"+(' OR '+changed if changed else ''))
            keys=set(new)
            keys.update(s.execute(f"SELECT {key} FROM orig.{q(t)} a LEFT JOIN main.{q(t)} b ON {on} WHERE b.{q(pk[t][0])} IS NULL"))
            changes[t]=keys
    else:
        assert previous is not None and seq>=previous[0]
        for t,k in s.execute(f'select distinct t,k from {J} where id>?',(previous[0],)):
            changes.setdefault(t,set()).add(tuple(json.loads(k)))
    stage={}
    for t,keys in changes.items():
        if not keys:continue
        where=' AND '.join(q(k)+'=?' for k in pk[t])
        updated=[]
        removed=[]
        for k in keys:
            row=s.execute(f'SELECT * FROM main.{q(t)} WHERE {where}',k).fetchone()
            if row is None:removed.append(k)
            else:updated.append(row)
        stage[t]=updated,removed
    for t in reversed(order):
        if t not in stage:continue
        _,removed=stage[t]
        where=' AND '.join(q(k)+'=%s' for k in pk[t])
        if removed:cur.executemany(f'DELETE FROM {q(t)} WHERE {where}',removed)
    for t in order:
        if t not in stage:continue
        rows,_=stage[t]
        if not rows:continue
        columns=cols[t]
        assignments=','.join(q(k)+'=VALUES('+q(k)+')' for k in columns if k not in pk[t])
        statement=f"INSERT INTO {q(t)} ({qq(columns)}) VALUES ("+','.join(['%s']*len(columns))+') ON DUPLICATE KEY UPDATE '+assignments
        for i in range(0,len(rows),1000):cur.executemany(statement,rows[i:i+1000])
    cur.execute('INSERT INTO _adx_migration_position VALUES(1,%s) ON DUPLICATE KEY UPDATE seq=VALUES(seq)',(seq,))
    m.commit()
    print(mode,'tables',len(stage),'keys',sum(map(len,changes.values())),'sequence',seq,flush=True)

if __name__=='__main__':main()

