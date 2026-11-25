import sqlite3,pymysql
from decimal import Decimal
s=sqlite3.connect('file:rehearsal.sqlite?mode=ro&immutable=1',uri=True)
m=pymysql.connect(read_default_file='/root/adx-mysql-setup/app.cnf',database='adx_platform')
cur=m.cursor()
def compare(name,query,keys):
    expected={r[:keys]:r[keys:] for r in s.execute(query)}
    cur.execute(query)
    actual={r[:keys]:r[keys:] for r in cur}
    assert expected.keys()==actual.keys(),name
    for key in expected:
        for x,y in zip(expected[key],actual[key]):
            if isinstance(x,float):
                assert abs(Decimal(str(x))-Decimal(str(y))) < Decimal('0.000001'),(name,key)
            else:
                assert x==y,(name,key)
    print(name,len(expected),'OK',flush=True)
compare('network_day_channel',"SELECT account,report_date,channel_id,count(*),sum(requests),sum(matched_requests),sum(impressions),sum(clicks),sum(revenue) FROM revenue_facts GROUP BY account,report_date,channel_id",3)
compare('domain_day_settlement',"SELECT report_date,domain,channel_id,network_code,revenue,upstream_revenue,settled_revenue,requests,matched_requests,impressions,clicks FROM dashboard_rest_daily",4)
compare('pdf_and_signatures',"SELECT id,signed_pdf,signature_data,counter_signature_data,signed_pdf_sha256 FROM channel_registration_contracts",1)
compare('credentials',"SELECT id,credential_ciphertext FROM soap_accounts",1)
print('RECONCILED')

