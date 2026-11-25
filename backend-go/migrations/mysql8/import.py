"""Copy a consistent AdX SQLite snapshot into an empty, socket-local AdX MySQL schema."""
import argparse
import graphlib
import re
import sqlite3
import sys
from pathlib import Path
import pymysql

def quote(name):
    if not re.fullmatch(r"\w+", name):
        raise ValueError("Unexpected identifier")
    return chr(96) + name + chr(96)

def definitions(sql):
    content = sql[sql.index("(")+1:sql.rindex(")")]
    start = depth = 0
    for i, c in enumerate(content):
        if c == "(":
            depth += 1
        elif c == ")":
            depth -= 1
        elif c == "," and not depth:
            yield content[start:i].strip()
            start = i+1
    yield content[start:].strip()

def mysql_schema(db, table, original):
    columns = list(db.execute(f"pragma table_info({quote(table)})"))
    declarations = dict((d.split()[0].lower(), d) for d in definitions(original))
    checks = [s[s.lower().index("check("):] for s in definitions(original) if "check(" in s.lower()]
    pk = [r[1] for r in sorted(columns,key=lambda r:r[5]) if r[5]]
    indexes = []
    for _, name, unique, origin, partial in db.execute(f"pragma index_list({quote(table)})"):
        if partial:
            raise ValueError(f"Partial index {name}")
        if origin != "pk":
            cols = [(r[2],r[3]) for r in db.execute(f"pragma index_xinfo({quote(name)})") if r[5]]
            indexes.append((name,unique,cols))
    indexed = set(pk) | {c for _,_,cols in indexes for c,_ in cols}
    sizes = dict(report_date=10,effective_from=10,network_code=64,root_domain=253,domain=253,
                 key_hash=64,token_hash=64,scope_type=32,kind=32,status=32,cadence=32,purpose=32,
                 bill_month=7,version=128,email=320,scope_value=512,category=512)
    fields = []
    for _, name, typ, required, default, primary in columns:
        native = typ.upper()
        if native == "TEXT" or native == "TIMESTAMP":
            if name in indexed or name.endswith("_at") or native=="TIMESTAMP":
                native = f"VARCHAR({sizes.get(name,40 if name.endswith('_at') else 512)})"
            else:
                native = "LONGTEXT"
        elif native=="INTEGER":
            native="BIGINT"
        elif native=="REAL":
            native="DOUBLE"
        elif native=="BLOB":
            native="LONGBLOB"
        else:
            raise ValueError(f"Unmapped type {table}.{name} {native}")
        decl = declarations.get(name, "").upper()
        col = [quote(name),native]
        if "COLLATE NOCASE" in decl:
            col.append("COLLATE utf8mb4_0900_as_ci")
        if required or primary:
            col.append("NOT NULL")
        if name=="id" and primary and ("AUTOINCREMENT" in decl or table=="adx_monthly_bills"):
            col.append("AUTO_INCREMENT")
        if default is not None:
            if default.upper()=="CURRENT_TIMESTAMP":
                default="(DATE_FORMAT(UTC_TIMESTAMP(),'%Y-%m-%d %H:%i:%s'))"
            elif native=="LONGTEXT":
                default="("+default+")"
            col.append("DEFAULT "+default)
        fields.append(" ".join(col))
    if pk:
        fields.append("PRIMARY KEY ("+",".join(map(quote,pk))+")")
    for name, unique, cols in indexes:
        if unique and table=="revenue_facts":
            # MySQL's index byte limit is smaller than the multi-field URL key.
            # Keep SQLite's nullable-hour semantics and hash the full text of each dimension.
            business = [c for c,_ in cols if c not in ("channel_id","report_date","hour")]
            digests = ",".join("SHA2("+quote(c)+",256)" for c in business)
            fields.append("dimension_digest BINARY(32) GENERATED ALWAYS AS (UNHEX(SHA2(CONCAT("+digests+"),256))) STORED INVISIBLE")
            fields.append("UNIQUE KEY fact_identity (channel_id,report_date,hour,dimension_digest)")
        else:
            parts=[]
            for c, desc in cols:
                prefix = ""
                if not unique and table=="revenue_facts" and c in ("account","ad_unit","domain","source_file"):
                    prefix="(160)"
                parts.append(quote(c)+prefix+(" DESC" if desc else ""))
            fields.append(("UNIQUE " if unique else "")+"KEY "+quote(name)+" ("+",".join(parts)+")")
    for _,seq,parent,child,col,onupdate,ondelete,_ in db.execute(f"pragma foreign_key_list({quote(table)})"):
        if seq:
            raise ValueError("Unexpected compound foreign key")
        fields.append(f"FOREIGN KEY ({quote(child)}) REFERENCES {quote(parent)}({quote(col)}) ON UPDATE {onupdate} ON DELETE {ondelete}")
    fields.extend(checks)
    return "CREATE TABLE "+quote(table)+" (\n"+",\n".join(fields)+"\n) ENGINE=InnoDB"

def main():
    parser=argparse.ArgumentParser(description=__doc__)
    parser.add_argument("snapshot",type=Path)
    parser.add_argument("client_config")
    args=parser.parse_args()
    source=sqlite3.connect(args.snapshot.resolve().as_uri()+"?mode=ro&immutable=1",uri=True)
    target=pymysql.connect(read_default_file=args.client_config,database="adx_platform",charset="utf8mb4",autocommit=False,unix_socket="/run/adx-mysql/mysql.sock")
    cur=target.cursor()
    cur.execute("SHOW TABLES")
    if cur.fetchone():
        sys.exit("Target must be an empty AdX database")
    tables=dict(source.execute("SELECT name,sql FROM sqlite_schema WHERE type='table' AND name NOT LIKE 'sqlite_%'"))
    dependencies={t:{r[2] for r in source.execute(f"pragma foreign_key_list({quote(t)})")} for t in tables}
    order=list(graphlib.TopologicalSorter(dependencies).static_order())
    for table in order:
        cur.execute(mysql_schema(source,table,tables[table]))
    print("Schema created",len(order),flush=True)
    seq=dict(source.execute("select name,seq from sqlite_sequence"))
    for table in order:
        rows=source.execute("SELECT * FROM "+quote(table))
        columns=[r[0] for r in rows.description]
        names=",".join(map(quote,columns))
        insert="INSERT INTO "+quote(table)+" ("+names+") VALUES ("+",".join(["%s"]*len(columns))+")"
        count=0
        while batch:=rows.fetchmany(2000):
            cur.executemany(insert,batch)
            target.commit()
            count+=len(batch)
        cur.execute("SELECT COUNT(*) FROM "+quote(table))
        if cur.fetchone()[0]!=count:
            raise RuntimeError("Count mismatch: "+table)
        if table in seq:
            cur.execute("ALTER TABLE "+quote(table)+" AUTO_INCREMENT="+str(seq[table]+1))
        print(table,count,flush=True)
    target.close()
    print("COPY_COMPLETE",flush=True)

if __name__=="__main__":
    main()

