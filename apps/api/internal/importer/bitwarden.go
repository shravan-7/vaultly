package importer

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/shravan-7/vaultly/internal/service"
)

// Bitwarden's JSON export ("File → Export vault → .json"), unencrypted.
// Logins become passwords, secure notes secure notes, SSH keys SSH keys;
// each item's own fields become custom fields (hidden ones stay hidden),
// and its folder a tag. Cards and identities have no type here.

type bwExport struct {
	Encrypted         bool       `json:"encrypted"`
	PasswordProtected bool       `json:"passwordProtected"`
	Folders           []bwFolder `json:"folders"`
	Items             *[]bwItem  `json:"items"`
}

type bwFolder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type bwItem struct {
	Type     int       `json:"type"`
	Name     string    `json:"name"`
	Notes    string    `json:"notes"`
	FolderID string    `json:"folderId"`
	Fields   []bwField `json:"fields"`
	Login    *struct {
		Username string `json:"username"`
		Password string `json:"password"`
		TOTP     string `json:"totp"`
		URIs     []struct {
			URI string `json:"uri"`
		} `json:"uris"`
	} `json:"login"`
	SSHKey *struct {
		PrivateKey     string `json:"privateKey"`
		PublicKey      string `json:"publicKey"`
		KeyFingerprint string `json:"keyFingerprint"`
	} `json:"sshKey"`
}

type bwField struct {
	Name  string  `json:"name"`
	Value *string `json:"value"`
	Type  int     `json:"type"`
}

// Bitwarden's item and field types.
const (
	bwLogin      = 1
	bwSecureNote = 2
	bwCard       = 3
	bwIdentity   = 4
	bwSSHKey     = 5

	bwFieldHidden = 1
	bwFieldLinked = 3
)

func parseBitwarden(content string) (Result, error) {
	var doc bwExport
	if err := json.Unmarshal([]byte(content), &doc); err != nil {
		return Result{}, fail("this isn't a Bitwarden JSON export: %s", jsonReason(err))
	}
	if doc.Encrypted || doc.PasswordProtected {
		return Result{}, fail("this Bitwarden export is encrypted: export the vault again as .json, not \"encrypted\"")
	}
	if doc.Items == nil {
		return Result{}, fail("this isn't a Bitwarden JSON export: it has no items")
	}
	if len(*doc.Items) > service.MaxImportRows {
		return Result{}, tooMany()
	}
	folders := map[string]string{}
	for i := range doc.Folders {
		folders[doc.Folders[i].ID] = doc.Folders[i].Name
	}
	var res Result
	for i := range *doc.Items {
		item := &(*doc.Items)[i]
		row := i + 1
		in, reason := bitwardenItem(item)
		if reason != "" {
			res.Problems = append(res.Problems, service.ImportProblem{Row: row, Label: item.Name, Reason: reason})
			continue
		}
		if t := tag(folders[item.FolderID]); t != "" {
			in.Tags = []string{t}
		}
		res.Rows = append(res.Rows, service.ImportRow{Row: row, Input: in})
	}
	return res, nil
}

func bitwardenItem(item *bwItem) (in service.SecretInput, reason string) {
	in = service.SecretInput{Label: oneLine(item.Name, 128)}
	switch item.Type {
	case bwLogin:
		in.Type = service.SecretTypePassword
		custom := newCustomFields(in.Type)
		in.Fields = service.SecretFields{"notes": item.Notes}
		if l := item.Login; l != nil {
			in.Fields["username"], in.Fields["password"] = l.Username, l.Password
			for n, u := range l.URIs {
				if n == 0 {
					in.Fields["url"] = u.URI
				} else {
					custom.add(fmt.Sprintf("URL %d", n+1), u.URI, false)
				}
			}
			oneTimeKey(&in, custom, "TOTP", l.TOTP)
		}
		bitwardenFields(custom, item.Fields)
		in.CustomFields = custom.list
	case bwSecureNote:
		in.Type = service.SecretTypeSecureNote
		in.Fields = service.SecretFields{fieldContent: item.Notes}
		custom := newCustomFields(in.Type)
		bitwardenFields(custom, item.Fields)
		in.CustomFields = custom.list
	case bwSSHKey:
		in.Type = service.SecretTypeSSHKey
		custom := newCustomFields(in.Type)
		if k := item.SSHKey; k != nil {
			in.Fields = service.SecretFields{"privateKey": k.PrivateKey, "publicKey": k.PublicKey}
			custom.add("Fingerprint", k.KeyFingerprint, false)
		}
		custom.add("Notes", item.Notes, false)
		bitwardenFields(custom, item.Fields)
		in.CustomFields = custom.list
	case bwCard:
		return in, "Bitwarden cards have no matching type here"
	case bwIdentity:
		return in, "Bitwarden identities have no matching type here"
	default:
		return in, fmt.Sprintf("Bitwarden item type %d isn't one Vaultly knows", item.Type)
	}
	return in, ""
}

// bitwardenFields adds an item's own fields; linked ones only point at
// another of its values, so they're left out.
func bitwardenFields(custom *customFields, fields []bwField) {
	for i := range fields {
		f := &fields[i]
		if f.Type == bwFieldLinked || f.Value == nil {
			continue
		}
		custom.add(f.Name, *f.Value, f.Type == bwFieldHidden)
	}
}

// jsonReason is a decoding error without Go's type names.
func jsonReason(err error) string {
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		return fmt.Sprintf("invalid JSON at byte %d", syntax.Offset)
	}
	return "its shape is unexpected"
}

// oneTimeKey keeps what makes an item's one-time codes: as a login's own field,
// or, when Vaultly can't make codes from it (Steam's, say), as a hidden custom
// field called name.
func oneTimeKey(in *service.SecretInput, custom *customFields, name, value string) {
	key, err := service.NormalizeOneTimeKey(value)
	if err != nil || in.Type != service.SecretTypePassword {
		custom.add(name, value, true)
		return
	}
	in.Fields["oneTimeKey"] = key
}
