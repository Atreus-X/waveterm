// Copyright 2026, Atreus-X (fork of Wave Terminal by Command Line Inc.)
// SPDX-License-Identifier: Apache-2.0

package remote

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/pem"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/wavetermdev/waveterm/pkg/blocklogger"
	"golang.org/x/crypto/ssh"
)

const (
	openSSHPrivateKeyPEMType = "OPENSSH PRIVATE KEY"
	openSSHPrivateKeyMagic   = "openssh-key-v1\x00"
	securityKeyTypePrefix    = "sk-"

	// agentSignHintDelay is how long an agent may take to sign before Wave says it is waiting. A key that
	// needs no confirmation signs in milliseconds, so a longer wait means the agent is asking for a
	// fingerprint, a PIN or a touch.
	agentSignHintDelay = 2 * time.Second
)

// IsSecurityKey reports whether a public key is a FIDO security key (sk-ssh-ed25519@openssh.com and
// sk-ecdsa-sha2-nistp256@openssh.com). Their private keys are only a handle: signing needs the hardware
// authenticator (a USB key, or Windows Hello), which an ssh-agent can reach and Wave cannot.
func IsSecurityKey(pubKey ssh.PublicKey) bool {
	return pubKey != nil && strings.HasPrefix(pubKey.Type(), securityKeyTypePrefix)
}

// PublicKeyFromOpenSSHPrivateKey reads the public key from the header of an OpenSSH private key file. That
// part of the file is never encrypted, so it works for passphrase-protected keys and without decrypting.
func PublicKeyFromOpenSSHPrivateKey(data []byte) (ssh.PublicKey, error) {
	block, _ := pem.Decode(data)
	if block == nil || block.Type != openSSHPrivateKeyPEMType {
		return nil, fmt.Errorf("not an OpenSSH private key")
	}
	body := block.Bytes
	if !bytes.HasPrefix(body, []byte(openSSHPrivateKeyMagic)) {
		return nil, fmt.Errorf("missing openssh-key-v1 header")
	}
	body = body[len(openSSHPrivateKeyMagic):]
	// cipher name, kdf name and kdf options come first, then the number of keys, then the first public key
	for i := 0; i < 3; i++ {
		_, rest, ok := readSSHString(body)
		if !ok {
			return nil, fmt.Errorf("truncated key header")
		}
		body = rest
	}
	if len(body) < 4 || binary.BigEndian.Uint32(body[:4]) < 1 {
		return nil, fmt.Errorf("key file holds no keys")
	}
	pubBlob, _, ok := readSSHString(body[4:])
	if !ok {
		return nil, fmt.Errorf("truncated public key")
	}
	return ssh.ParsePublicKey(pubBlob)
}

func readSSHString(data []byte) (value []byte, rest []byte, ok bool) {
	if len(data) < 4 {
		return nil, nil, false
	}
	n := binary.BigEndian.Uint32(data[:4])
	if uint64(n) > uint64(len(data)-4) {
		return nil, nil, false
	}
	return data[4 : 4+n], data[4+n:], true
}

func signersHoldKey(signers []ssh.Signer, pubKey ssh.PublicKey) bool {
	want := pubKey.Marshal()
	for _, signer := range signers {
		if bytes.Equal(signer.PublicKey().Marshal(), want) {
			return true
		}
	}
	return false
}

// SecurityKeyFileMessage says what happens to an IdentityFile that holds a FIDO security key. It returns ""
// when the file is not one. Wave cannot sign with the file itself, so the key is used only if the agent has it.
func SecurityKeyFileMessage(identityFile string, fileData []byte, agentSigners []ssh.Signer) string {
	pubKey, err := PublicKeyFromOpenSSHPrivateKey(fileData)
	if err != nil || !IsSecurityKey(pubKey) {
		return ""
	}
	if signersHoldKey(agentSigners, pubKey) {
		return fmt.Sprintf("%q is a security key and your ssh-agent holds it, so the agent will sign with it", identityFile)
	}
	return fmt.Sprintf("%q is a security key (FIDO) file. Wave signs with it through your ssh-agent, which can reach the key or Windows Hello. Add it with: ssh-add %s", identityFile, identityFile)
}

// agentWaitSigner tells the user, in the connection's log, when an agent key may be waiting for a fingerprint,
// a PIN or a touch. Without it the block just looks stuck while the authenticator waits for the user.
type agentWaitSigner struct {
	signer  ssh.Signer
	hint    func(msg string)
	delay   time.Duration
	isFIDO  bool
	display string
}

// WrapAgentSigners wraps signers from an ssh-agent so a wait for the user shows in the connection log.
func WrapAgentSigners(connCtx context.Context, signers []ssh.Signer) []ssh.Signer {
	hint := func(msg string) {
		blocklogger.Infof(connCtx, "[conndebug] %s\n", msg)
	}
	return wrapAgentSignersWithHint(signers, hint, agentSignHintDelay)
}

func wrapAgentSignersWithHint(signers []ssh.Signer, hint func(msg string), delay time.Duration) []ssh.Signer {
	out := make([]ssh.Signer, 0, len(signers))
	for _, signer := range signers {
		out = append(out, &agentWaitSigner{
			signer:  signer,
			hint:    hint,
			delay:   delay,
			isFIDO:  IsSecurityKey(signer.PublicKey()),
			display: signer.PublicKey().Type(),
		})
	}
	return out
}

func (s *agentWaitSigner) PublicKey() ssh.PublicKey {
	return s.signer.PublicKey()
}

func (s *agentWaitSigner) Sign(rand io.Reader, data []byte) (*ssh.Signature, error) {
	return s.SignWithAlgorithm(rand, data, "")
}

func (s *agentWaitSigner) SignWithAlgorithm(rand io.Reader, data []byte, algorithm string) (*ssh.Signature, error) {
	stop := s.startWaitHint()
	defer stop()
	if algSigner, ok := s.signer.(ssh.AlgorithmSigner); ok && algorithm != "" {
		return algSigner.SignWithAlgorithm(rand, data, algorithm)
	}
	return s.signer.Sign(rand, data)
}

// startWaitHint reports the wait right away for a security key, which always needs the user, and after a delay
// for other agent keys, which only sometimes do (a password manager asking for a fingerprint, for example).
func (s *agentWaitSigner) startWaitHint() (stop func()) {
	if s.isFIDO {
		s.hint(fmt.Sprintf("waiting for you to confirm on your security key or with your fingerprint or PIN (%s)...", s.display))
		return func() {}
	}
	var mu sync.Mutex
	done := false
	timer := time.AfterFunc(s.delay, func() {
		mu.Lock()
		defer mu.Unlock()
		if done {
			return
		}
		s.hint(fmt.Sprintf("still waiting for your ssh-agent to sign (%s); it may be asking for a fingerprint, PIN or touch...", s.display))
	})
	return func() {
		mu.Lock()
		defer mu.Unlock()
		done = true
		timer.Stop()
	}
}
