package domain

import (
	"encoding/json"
	"time"
)

type SpecterScript struct {
	Identifier    string   `json:"identifier"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	Documentation string   `json:"documentation"`
	ScriptBlock   string   `json:"scriptBlock"`
	Version       int      `json:"version"`
	IsPremium     bool     `json:"isPremium"`
	Labels        []string `json:"labels"`
	Enabled       bool     `json:"enabled"`
}

type AddWordlistRequest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Content     string   `json:"content"`
}

type WordlistResponse struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Tags        []string  `json:"tags"`
	Content     string    `json:"content"`
	EntryCount  int       `json:"entryCount"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type Listener struct {
	Prefix          string `json:"prefix"`
	Enabled         bool   `json:"enabled"`
	CertificateName string `json:"certificateName"`
	Runtime         bool   `json:"runtime"`
	Status          string `json:"status"`
	RuntimeError    string `json:"runtimeError"`
}

type AddHTTPListenerRequest struct {
	Prefix          string `json:"prefix"`
	CertificateName string `json:"certificateName"`
}

type UpdateListenerRequest struct {
	Prefix  string `json:"prefix"`
	Enabled bool   `json:"enabled"`
}

type CertificateInfo struct {
	Name               string    `json:"name"`
	Country            string    `json:"country"`
	State              string    `json:"state"`
	Locality           string    `json:"locality"`
	Organization       string    `json:"organization"`
	OrganizationalUnit string    `json:"organizationalUnit"`
	CommonName         string    `json:"commonName"`
	Start              time.Time `json:"start"`
	End                time.Time `json:"end"`
	FingerprintSHA256  string    `json:"fingerprintSha256"`
	HasPrivateKey      bool      `json:"hasPrivateKey"`
}

type GenerateCertificateRequest struct {
	Name       string   `json:"name"`
	CommonName string   `json:"commonName"`
	SANs       []string `json:"sans"`
	ValidDays  int      `json:"validDays"`
}

type SpecterModuleInfo struct {
	Name           string   `json:"name"`
	Version        string   `json:"version"`
	RuntimeVersion string   `json:"runtimeVersion"`
	Cmdlets        []string `json:"cmdlets"`
}

type NotebookRequest struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Cells       []json.RawMessage `json:"cells"`
}

type PowerShellNotebook struct {
	ID          int64             `json:"id"`
	NotebookID  string            `json:"notebookId"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	TimeCreated time.Time         `json:"timeCreated"`
	TimeUpdated time.Time         `json:"timeUpdated"`
	Cells       []json.RawMessage `json:"cells"`
}
