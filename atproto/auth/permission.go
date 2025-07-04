package auth

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

var (
	ErrInvalidPermissionSyntax = errors.New("invalid permission syntax")
	ErrUnknownScope            = errors.New("unknown scope type")
)

type Permission struct {
	Type     string `json:"type,omitempty"`
	Resource string `json:"resource"`

	// repo
	Collections []string `json:"collection,omitempty"`
	Action      string   `json:"action,omitempty"`

	// rpc
	Endpoints []string `json:"lxm,omitempty"`
	Audience  string   `json:"aud,omitempty"`

	// blob
	MaxSize *uint64  `json:"maxSize,omitempty"`
	Accept  []string `json:"accept,omitempty"`

	// account
	Read   []string `json:"read,omitempty"`
	Manage []string `json:"manage,omitempty"`

	// identity
	DID []string `json:"did,omitempty"`
	PLC []string `json:"plc,omitempty"`

	// include
	PermissionSet string `json:"permissionSet,omitempty"`
}

func (p *Permission) Scope() string {

	positional := ""
	params := make(url.Values)

	switch p.Resource {
	case "repo":
		if len(p.Collections) == 1 {
			positional = p.Collections[0]
		} else if len(p.Collections) > 1 {
			params["collection"] = p.Collections
		}
		if p.Action != "" {
			params.Set("action", p.Action)
		}
	case "rpc":
		if len(p.Endpoints) == 1 {
			positional = p.Endpoints[0]
		} else if len(p.Endpoints) > 1 {
			params["lxm"] = p.Endpoints
		}
		if p.Audience != "" {
			params.Set("aud", p.Audience)
		}
	case "blob":
		if p.MaxSize != nil {
			params.Set("maxSize", strconv.Itoa(int(*p.MaxSize)))
		}
		if len(p.Accept) == 1 {
			positional = p.Accept[0]
		} else if len(p.Accept) > 1 {
			params["accept"] = p.Accept
		}
	case "account":
		if len(p.Read) == 1 {
			positional = p.Read[0]
		} else if len(p.Read) > 1 {
			params["read"] = p.Read
		}
		if len(p.Manage) > 0 {
			params["manage"] = p.Manage
		}
	case "identity":
		if len(p.DID) == 1 {
			positional = p.DID[0]
		} else if len(p.DID) > 1 {
			params["did"] = p.DID
		}
		if len(p.PLC) > 0 {
			params["plc"] = p.PLC
		}
	case "include":
		if p.PermissionSet != "" {
			positional = p.PermissionSet
		}
		// TODO: other params...
		if p.Audience != "" {
			params.Set("aud", p.Audience)
		}
	default:
		return ""
	}

	scope := p.Resource
	if positional != "" {
		scope = scope + ":" + positional
	}
	if len(params) > 0 {
		scope = scope + "?" + params.Encode()
	}
	return scope
}

func ParseScope(scope string) (*Permission, error) {

	front, query, _ := strings.Cut(scope, "?")
	resource, positional, _ := strings.Cut(front, ":")

	params, err := url.ParseQuery(query)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPermissionSyntax, err)
	}

	p := Permission{
		Type:     "permission",
		Resource: resource,
	}

	// TODO: should unknown fields be an error?
	// TODO: could pre-parse in all the various fields? and then just positional per type
	switch resource {
	case "repo":
		if params.Has("collection") {
			if positional != "" {
				return nil, ErrInvalidPermissionSyntax
			}
			p.Collections = params["collection"]
		}
		if positional != "" {
			p.Collections = []string{positional}
		}
		p.Action = params.Get("action")
	case "rpc":
		if params.Has("lxm") {
			if positional != "" {
				return nil, ErrInvalidPermissionSyntax
			}
			p.Endpoints = params["lxm"]
		}
		if positional != "" {
			p.Endpoints = []string{positional}
		}
		p.Audience = params.Get("aud")
	case "blob":
		if params.Has("accept") {
			if positional != "" {
				return nil, ErrInvalidPermissionSyntax
			}
			p.Accept = params["accept"]
		}
		if positional != "" {
			p.Accept = []string{positional}
		}
		if params.Has("maxSize") {
			v, err := strconv.ParseUint(params.Get("maxSize"), 10, 64)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", ErrInvalidPermissionSyntax, err)
			}
			p.MaxSize = &v
		}
	case "account":
		if params.Has("read") {
			if positional != "" {
				return nil, ErrInvalidPermissionSyntax
			}
			p.Read = params["read"]
		}
		if positional != "" {
			p.Read = []string{positional}
		}
		p.Manage = params["manage"]
	case "identity":
		if params.Has("did") {
			if positional != "" {
				return nil, ErrInvalidPermissionSyntax
			}
			p.DID = params["did"]
		}
		if positional != "" {
			p.DID = []string{positional}
		}
		p.PLC = params["plc"]
	case "include":
		if params.Has("permissionSet") {
			if positional != "" {
				return nil, ErrInvalidPermissionSyntax
			}
			p.PermissionSet = params.Get("permissionSet")
		}
		if positional != "" {
			p.PermissionSet = positional
		}
		// TODO: also parse most other params...
		p.Audience = params.Get("aud")
	default:
		return nil, ErrUnknownScope
	}
	return &p, nil
}
