package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"strconv"
)

// Tanda tangan gateway dihitung sendiri dari dokumentasinya, tidak memakai
// app/services/payment, supaya rumus yang berubah di sana ketahuan di sini.

func hmac256(key, s string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(s))
	return hex.EncodeToString(m.Sum(nil))
}

func tpSign(merchant, ref string, amount int64, key string) string {
	return hmac256(key, merchant+ref+strconv.FormatInt(amount, 10))
}

func tpCallbackSign(raw []byte, key string) string { return hmac256(key, string(raw)) }

func ipSign(va, key string, body []byte) string {
	sum := sha256.Sum256(body)
	return hmac256(key, "POST:"+va+":"+hex.EncodeToString(sum[:])+":"+key)
}

func ipCallbackSign(va, key string, raw []byte) string {
	return hmac256(key, "POST:"+va+":"+string(raw)+":"+key)
}

func mtSign(orderID, code, gross, key string) string {
	h := sha512.Sum512([]byte(orderID + code + gross + key))
	return hex.EncodeToString(h[:])
}

// mtNotification adalah isi notifikasi Midtrans.
type mtNotification struct {
	OrderID           string `json:"order_id"`
	StatusCode        string `json:"status_code"`
	GrossAmount       string `json:"gross_amount"`
	SignatureKey      string `json:"signature_key"`
	TransactionID     string `json:"transaction_id"`
	TransactionStatus string `json:"transaction_status"`
	FraudStatus       string `json:"fraud_status"`
}
