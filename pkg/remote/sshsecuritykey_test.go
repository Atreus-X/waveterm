// Copyright 2026, Atreus-X (fork of Wave Terminal by Command Line Inc.)
// SPDX-License-Identifier: Apache-2.0

package remote

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/pem"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func sshString(b []byte) []byte {
	out := make([]byte, 4, 4+len(b))
	binary.BigEndian.PutUint32(out, uint32(len(b)))
	return append(out, b...)
}

func makeSecurityKeyPublicKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	var blob []byte
	blob = append(blob, sshString([]byte("sk-ssh-ed25519@openssh.com"))...)
	blob = append(blob, sshString(pub)...)
	blob = append(blob, sshString([]byte("ssh:"))...)
	parsed, err := ssh.ParsePublicKey(blob)
	if err != nil {
		t.Fatalf("parse security key: %v", err)
	}
	return parsed
}

func makeOpenSSHKeyFile(pubKey ssh.PublicKey, cipher string) []byte {
	var body []byte
	body = append(body, []byte(openSSHPrivateKeyMagic)...)
	body = append(body, sshString([]byte(cipher))...)
	body = append(body, sshString([]byte("none"))...)
	body = append(body, sshString(nil)...)
	body = append(body, 0, 0, 0, 1)
	body = append(body, sshString(pubKey.Marshal())...)
	body = append(body, sshString([]byte("private section is not read"))...)
	return pem.EncodeToMemory(&pem.Block{Type: openSSHPrivateKeyPEMType, Bytes: body})
}

func makeEd25519Signer(t *testing.T) ssh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	return signer
}

type fakeSecurityKeySigner struct {
	pub ssh.PublicKey
}

func (f *fakeSecurityKeySigner) PublicKey() ssh.PublicKey { return f.pub }
func (f *fakeSecurityKeySigner) Sign(rand io.Reader, data []byte) (*ssh.Signature, error) {
	return &ssh.Signature{Format: f.pub.Type(), Blob: []byte("sig")}, nil
}

type slowSigner struct {
	ssh.Signer
	wait time.Duration
}

func (s *slowSigner) Sign(rand io.Reader, data []byte) (*ssh.Signature, error) {
	time.Sleep(s.wait)
	return s.Signer.Sign(rand, data)
}

type hintRecorder struct {
	mu   sync.Mutex
	msgs []string
}

func (h *hintRecorder) add(msg string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.msgs = append(h.msgs, msg)
}

func (h *hintRecorder) get() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.msgs...)
}

func TestIsSecurityKey(t *testing.T) {
	if !IsSecurityKey(makeSecurityKeyPublicKey(t)) {
		t.Fatalf("sk-ssh-ed25519 key should be a security key")
	}
	if IsSecurityKey(makeEd25519Signer(t).PublicKey()) {
		t.Fatalf("plain ed25519 key should not be a security key")
	}
	if IsSecurityKey(nil) {
		t.Fatalf("nil key should not be a security key")
	}
}

func TestPublicKeyFromOpenSSHPrivateKey(t *testing.T) {
	pub := makeSecurityKeyPublicKey(t)
	for _, cipher := range []string{"none", "aes256-ctr"} {
		got, err := PublicKeyFromOpenSSHPrivateKey(makeOpenSSHKeyFile(pub, cipher))
		if err != nil {
			t.Fatalf("cipher %s: %v", cipher, err)
		}
		if string(got.Marshal()) != string(pub.Marshal()) {
			t.Fatalf("cipher %s: public key differs", cipher)
		}
	}
}

func TestPublicKeyFromOpenSSHPrivateKeyRejectsBadInput(t *testing.T) {
	good := makeOpenSSHKeyFile(makeSecurityKeyPublicKey(t), "none")
	block, _ := pem.Decode(good)
	cases := map[string][]byte{
		"empty":         nil,
		"not pem":       []byte("hello"),
		"wrong type":    pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: block.Bytes}),
		"no magic":      pem.EncodeToMemory(&pem.Block{Type: openSSHPrivateKeyPEMType, Bytes: []byte("nope")}),
		"truncated":     pem.EncodeToMemory(&pem.Block{Type: openSSHPrivateKeyPEMType, Bytes: block.Bytes[:len(openSSHPrivateKeyMagic)+6]}),
		"truncated pub": pem.EncodeToMemory(&pem.Block{Type: openSSHPrivateKeyPEMType, Bytes: block.Bytes[:len(openSSHPrivateKeyMagic)+4+4+4+4+4+4+8]}),
	}
	for name, data := range cases {
		if _, err := PublicKeyFromOpenSSHPrivateKey(data); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestSecurityKeyFileMessage(t *testing.T) {
	pub := makeSecurityKeyPublicKey(t)
	file := makeOpenSSHKeyFile(pub, "none")

	msg := SecurityKeyFileMessage("~/.ssh/id_ed25519_sk", file, nil)
	if !strings.Contains(msg, "ssh-add ~/.ssh/id_ed25519_sk") {
		t.Errorf("without an agent key the message should say how to add it, got %q", msg)
	}

	agent := []ssh.Signer{makeEd25519Signer(t), &fakeSecurityKeySigner{pub: pub}}
	msg = SecurityKeyFileMessage("~/.ssh/id_ed25519_sk", file, agent)
	if !strings.Contains(msg, "agent holds it") || strings.Contains(msg, "ssh-add") {
		t.Errorf("with the key in the agent the message should say so, got %q", msg)
	}

	plain := makeOpenSSHKeyFile(makeEd25519Signer(t).PublicKey(), "none")
	if got := SecurityKeyFileMessage("~/.ssh/id_ed25519", plain, nil); got != "" {
		t.Errorf("a plain key file should give no message, got %q", got)
	}
	if got := SecurityKeyFileMessage("~/.ssh/other", []byte("garbage"), nil); got != "" {
		t.Errorf("a non-key file should give no message, got %q", got)
	}
}

func TestAgentWaitSignerHintsForSecurityKeyAtOnce(t *testing.T) {
	rec := &hintRecorder{}
	signers := wrapAgentSignersWithHint([]ssh.Signer{&fakeSecurityKeySigner{pub: makeSecurityKeyPublicKey(t)}}, rec.add, time.Hour)
	if _, err := signers[0].Sign(rand.Reader, []byte("data")); err != nil {
		t.Fatalf("sign: %v", err)
	}
	msgs := rec.get()
	if len(msgs) != 1 || !strings.Contains(msgs[0], "waiting for you to confirm") {
		t.Fatalf("expected one confirm hint, got %v", msgs)
	}
	if !IsSecurityKey(signers[0].PublicKey()) {
		t.Fatalf("wrapped signer must keep the public key")
	}
}

func TestAgentWaitSignerStaysQuietForFastKeys(t *testing.T) {
	rec := &hintRecorder{}
	signers := wrapAgentSignersWithHint([]ssh.Signer{makeEd25519Signer(t)}, rec.add, 200*time.Millisecond)
	if _, err := signers[0].Sign(rand.Reader, []byte("data")); err != nil {
		t.Fatalf("sign: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	if msgs := rec.get(); len(msgs) != 0 {
		t.Fatalf("a fast key should give no hint, got %v", msgs)
	}
}

func TestAgentWaitSignerHintsForSlowKeys(t *testing.T) {
	rec := &hintRecorder{}
	slow := &slowSigner{Signer: makeEd25519Signer(t), wait: 400 * time.Millisecond}
	signers := wrapAgentSignersWithHint([]ssh.Signer{slow}, rec.add, 100*time.Millisecond)
	if _, err := signers[0].Sign(rand.Reader, []byte("data")); err != nil {
		t.Fatalf("sign: %v", err)
	}
	msgs := rec.get()
	if len(msgs) != 1 || !strings.Contains(msgs[0], "still waiting") {
		t.Fatalf("a slow key should give one hint, got %v", msgs)
	}
}

func TestAgentWaitSignerKeepsAlgorithmSelection(t *testing.T) {
	signer := makeEd25519Signer(t)
	wrapped := wrapAgentSignersWithHint([]ssh.Signer{signer}, func(string) {}, time.Hour)[0]
	algSigner, ok := wrapped.(ssh.AlgorithmSigner)
	if !ok {
		t.Fatalf("wrapped signer must implement AlgorithmSigner")
	}
	sig, err := algSigner.SignWithAlgorithm(rand.Reader, []byte("data"), ssh.KeyAlgoED25519)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if err := signer.PublicKey().Verify([]byte("data"), sig); err != nil {
		t.Fatalf("signature does not verify: %v", err)
	}
}
