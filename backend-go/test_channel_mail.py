import base64
import unittest
from email.message import EmailMessage
from unittest.mock import MagicMock
import channel_mail


class MailTest(unittest.TestCase):
    def setUp(self):
        self.client = MagicMock()
        self.client.select.return_value = ("OK", [])
        self.args = dict(folder="inbox", peer="peer@example.org", sender="desk@example.org")
        self.msg = EmailMessage()
        self.msg["From"] = self.args["peer"]
        self.msg["To"] = self.args["sender"]
        self.msg["Subject"] = "十一月"
        self.msg.set_content("<script>hidden</script><p>收到</p>", subtype="html")

    def test_detail_and_identity(self):
        raw = self.msg.as_bytes()
        self.client.uid.return_value = ("OK", [(b"1 (UID 7 RFC822.SIZE 500 BODY[]", raw), b")"])
        self.args["uid"] = 7
        result = channel_mail.run(self.client, self.args)
        self.assertEqual(result["items"][0]["body"], "收到")
        self.assertEqual(result["items"][0]["subject"], "十一月")
        self.assertIn("BODY.PEEK", self.client.uid.call_args[0][-1])
        for key in ["peer", "sender"]:
            args = dict(self.args, **{key:"other@example.org"})
            self.assertEqual(channel_mail.run(self.client, args)["items"], [])

    def test_outgoing(self):
        self.assertTrue(channel_mail.visible(self.msg, self.args["sender"], self.args["peer"], True))
        self.msg.replace_header("Subject", "合同验证码")
        self.assertFalse(channel_mail.visible(self.msg, self.args["sender"], self.args["peer"], True))
        arg = dict(folder="sent", id="<test@example.org>", append=base64.b64encode(self.msg.as_bytes()))
        self.client.uid.return_value = ("OK", [b"7"])
        channel_mail.run(self.client, arg)
        self.client.append.assert_not_called()
        self.client.uid.return_value = ("OK", [b""])
        self.client.append.return_value = ("OK", [])
        channel_mail.run(self.client, arg)
        self.client.append.assert_called_once()
