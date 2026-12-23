"""Read only the platform's correspondence with one server-selected channel."""
import base64
import email
import email.policy
import email.utils
import imaplib
import json
import os
import re
import ssl
import sys
from html.parser import HTMLParser
from datetime import timezone


class Plain(HTMLParser):
    def __init__(self):
        super().__init__()
        self.text = []
        self.skip = 0

    def handle_starttag(self, tag, attrs):
        if tag in ("script", "style", "head"):
            self.skip += 1
        if tag in ("p", "br", "div", "li", "tr"):
            self.text.append("\n")

    def handle_endtag(self, tag):
        if tag in ("script", "style", "head"):
            self.skip = max(0, self.skip - 1)

    def handle_data(self, data):
        if not self.skip:
            self.text.append(data)


def visible(msg, peer, sender, sent):
    def addresses(field):
        return [a.casefold() for _, a in email.utils.getaddresses(msg.get_all(field, []))]
    if sent:
        if addresses("From") != [sender] or addresses("To") != [peer]:
            return False
        if re.search(r"verification|one.time|password reset|验证码|重置密码", str(msg.get("Subject", "")), re.I):
            return False
        return True
    return addresses("From") == [peer] and sender in (addresses("To") + addresses("Cc") + addresses("Delivered-To"))


def plain(msg):
    part = msg.get_body(preferencelist=("plain", "html"))
    if not part:
        return ""
    try:
        text = part.get_content()
    except (UnicodeError, LookupError):
        text = (part.get_payload(decode=True) or b"").decode("utf-8", "replace")
    if part.get_content_type() == "text/html":
        parser = Plain()
        parser.feed(text)
        text = "".join(parser.text)
    return re.sub(r"\n{3,}", "\n\n", text.replace("\r", "")).strip()


def run(client, arg):
    sent = arg["folder"] == "sent"
    folder = os.environ.get("MAIL_SENT_FOLDER", "Sent Items") if sent else "INBOX"
    folder = '"' + folder.replace("\\", "\\\\").replace('"', '\\"') + '"'
    if client.select(folder, readonly=True)[0] != "OK":
        raise ValueError("mail folder unavailable")
    if "append" in arg:
        status, result = client.uid("search", None, "HEADER", "Message-ID", arg["id"])
        if status != "OK":
            raise ValueError("search failed")
        if not result[0]:
            if client.append(folder, r"(\Seen)", None, base64.b64decode(arg["append"]))[0] != "OK":
                raise ValueError("append failed")
        return {}
    peer = arg["peer"].casefold()
    sender = arg["sender"].casefold()
    cursor = arg.get("before", 0)
    uid = arg.get("uid", 0)
    if uid:
        ids = [str(uid).encode()]
        more = False
    else:
        quoted = '"' + peer.replace("\\", "\\\\").replace('"', '\\"') + '"'
        status, result = client.uid("search", None, "TO" if sent else "FROM", quoted)
        if status != "OK":
            raise ValueError("search failed")
        ids = [i for i in result[0].split() if not cursor or int(i) < cursor]
        more = len(ids) > 20
        ids = ids[-20:]
    items = []
    if ids:
        fields = "BODY.PEEK[]<0.524288>" if uid else "BODY.PEEK[HEADER.FIELDS (FROM TO CC DELIVERED-TO DATE SUBJECT MESSAGE-ID)]"
        status, data = client.uid("fetch", b",".join(ids), "(UID RFC822.SIZE " + fields + ")")
        if status != "OK":
            raise ValueError("fetch failed")
        for row in data:
            if not isinstance(row, tuple):
                continue
            meta, raw = row
            key = int(re.search(rb"UID (\d+)", meta)[1])
            if str(key).encode() not in ids:
                continue
            msg = email.message_from_bytes(raw, policy=email.policy.default)
            if not visible(msg, peer, sender, sent):
                continue
            date = ""
            try:
                ts = email.utils.parsedate_to_datetime(str(msg.get("Date", "")))
                if ts.tzinfo:
                    date = ts.astimezone(timezone.utc).isoformat()
            except (ValueError, TypeError, OverflowError):
                pass
            item = {"uid": key, "date": date, "subject": str(msg.get("Subject", ""))[:500]}
            if uid:
                text = plain(msg)
                item.update(body=text[:60000], truncated=len(text) > 60000 or len(raw) < int(re.search(rb"RFC822.SIZE (\d+)", meta)[1]))
                mid = str(msg.get("Message-ID", ""))
                if re.fullmatch(r"<[!-~]{1,300}>", mid):
                    item["messageId"] = mid
            items.append(item)
    return {"items": sorted(items, key=lambda x: -x["uid"]), "before": int(ids[0]) if more else 0}


if __name__ == "__main__":
    arg = json.load(sys.stdin)
    with imaplib.IMAP4_SSL(os.environ["MAIL_HOST"], int(os.environ["MAIL_PORT"]),
                           ssl_context=ssl.create_default_context(), timeout=10) as client:
        client.login(os.environ["MAIL_USER"], os.environ["MAIL_PASSWORD"])
        print(json.dumps(run(client, arg)))
