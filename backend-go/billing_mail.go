package main

import (
	"context"
	"fmt"
	"net/mail"
	"strings"
	"time"
)

func channelBillDispatchEmailMessage(recipient, channelName, month string, amount billAmount, amountUSD string) ([]byte, error) {
	from := strings.TrimSpace(envDefault("CONTRACT_MAIL_FROM", "adx@oa.geekforest.ai"))
	fromAddress, err := mail.ParseAddress(from)
	if err != nil || fromAddress.Address != from || strings.ContainsAny(from, "\r\n") {
		return nil, fmt.Errorf("invalid_billing_mail_sender")
	}
	toAddress, err := mail.ParseAddress(strings.TrimSpace(recipient))
	if err != nil || toAddress.Address != strings.TrimSpace(recipient) || strings.ContainsAny(recipient, "\r\n") {
		return nil, fmt.Errorf("invalid_billing_mail_recipient")
	}
	body := fmt.Sprintf("尊敬的%s：\r\n\r\n%s账单已下发，请登录渠道后台查看账单并上传发票。\r\n\r\n账期：%s\r\n下发金额：%s %s\r\n下发时 USD 等值：$%s\r\n金额说明：以上是核减后金额，已扣除当月付款单核减，不是原始流水。\r\n渠道后台：https://adxpub.geekforest.ai\r\n\r\n如有账单问题，请回复本邮件联系运营团队。\r\n", channelName, month, month, amount.Currency, amount.Value.StringFixed(2), amountUSD)
	content := fmt.Sprintf("From: %s\r\nTo: %s\r\nReply-To: %s\r\nDate: %s\r\nMessage-ID: %s\r\nSubject: AdX %s 账单已下发（核减后金额）\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s", contractFromHeader(from), recipient, from, time.Now().UTC().Format(time.RFC1123Z), contractMailMessageID(from), month, body)
	return []byte(content), nil
}

func billMailCopy(recipient string) *mailCopy {
	address := envDefault("BILLING_MAIL_CC", "")
	if address == "" || strings.EqualFold(address, strings.TrimSpace(recipient)) {
		return nil
	}
	if !validMailbox(address) {
		return &mailCopy{err: fmt.Errorf("invalid_billing_mail_cc")}
	}
	return &mailCopy{address: address}
}

func sendChannelBillDispatchEmail(ctx context.Context, recipient, channelName, month string, amount billAmount, amountUSD string, cc *mailCopy) error {
	if strings.TrimSpace(recipient) == "" {
		return fmt.Errorf("billing_mail_recipient_missing")
	}
	message, err := channelBillDispatchEmailMessage(recipient, channelName, month, amount, amountUSD)
	if err != nil {
		return err
	}
	return sendRawEmail(ctx, recipient, message, cc)
}
