package auth

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/bluesky-social/indigo/atproto/syntax"
)

var (
	ErrInvalidPermissionSyntax = errors.New("invalid permission syntax")
	ErrUnknownScope            = errors.New("unknown scope type")
)

type GenericPermission struct {
	Resource   string     `json:"resource"`
	Positional string     `json:"positional"`
	Params     url.Values `json:"params"`
}

type Permission struct {
	Type     string `json:"type,omitempty"`
	Resource string `json:"resource"`

	// common params (eg, identity, account)
	Attribute string   `json:"attr,omitempty"`
	Action    []string `json:"action,omitempty"`
	Audience  string   `json:"aud,omitempty"`

	// repo
	Collections []string `json:"collection,omitempty"`

	// rpc
	Endpoints []string `json:"lxm,omitempty"`

	// blob
	Accept []string `json:"accept,omitempty"`

	// include
	NSID string `json:"nsid,omitempty"`
}

func (p *Permission) Scope() string {

	positional := ""
	params := make(url.Values)

	switch p.Resource {
	case "account":
		if p.Attribute != "" {
			positional = p.Attribute
		}
		if len(p.Action) != 0 {
			params["action"] = p.Action
		}
	case "blob":
		if len(p.Accept) == 1 {
			positional = p.Accept[0]
		} else if len(p.Accept) > 1 {
			params["accept"] = p.Accept
		}
	case "identity":
		if p.Attribute != "" {
			positional = p.Attribute
		}
	case "include":
		if p.NSID != "" {
			positional = p.NSID
		}
		// TODO: other params...
		if p.Audience != "" {
			params.Set("aud", p.Audience)
		}
	case "repo":
		if len(p.Collections) == 1 {
			positional = p.Collections[0]
		} else if len(p.Collections) > 1 {
			params["collection"] = p.Collections
		}
		if len(p.Action) != 0 {
			params["action"] = p.Action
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

func ParseGenericScope(scope string) (*GenericPermission, error) {

	front, query, _ := strings.Cut(scope, "?")
	resource, positional, _ := strings.Cut(front, ":")

	params, err := url.ParseQuery(query)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidPermissionSyntax, err)
	}

	p := GenericPermission{
		Resource:   resource,
		Positional: positional,
		Params:     params,
	}
	return &p, nil
}

// TODO: improve this function
func validBlobAccept(accept string) bool {
	if accept == "*/*" {
		return true
	}
	parts := strings.SplitN(accept, "/", 3)
	if len(parts) != 2 {
		return false
	}
	if parts[0] == "*" {
		return false
	}
	if parts[1] == "**" {
		return false
	}
	return true
}

// TODO: improve this function
func validServiceRef(accept string) bool {
	parts := strings.SplitN(accept, "#", 3)
	if len(parts) != 2 {
		return false
	}
	_, err := syntax.ParseDID(parts[0])
	if err != nil {
		return false
	}
	if len(parts[1]) == 0 {
		return false
	}
	return true
}

func ParseScope(scope string) (*Permission, error) {
	// TODO: should unknown params be an error?

	g, err := ParseGenericScope(scope)
	if err != nil {
		return nil, err
	}

	p := Permission{
		Type:     "permission",
		Resource: g.Resource,
	}

	switch g.Resource {
	case "account":
		for k, _ := range g.Params {
			if !(k == "attr" || k == "action") {
				return nil, fmt.Errorf("%w: unexpected param: %s", ErrInvalidPermissionSyntax, k)
			}
		}
		if g.Params.Has("attr") {
			if g.Positional != "" || len(g.Params["attr"]) != 1 {
				return nil, ErrInvalidPermissionSyntax
			}
			p.Attribute = g.Params.Get("attr")
		}
		if g.Positional != "" {
			p.Attribute = g.Positional
		}
		if p.Attribute == "" {
			return nil, ErrInvalidPermissionSyntax
		}
		if p.Attribute != "" && p.Attribute != "email" && p.Attribute != "repo" {
			return nil, ErrInvalidPermissionSyntax
		}
		if len(g.Params["action"]) > 1 {
			return nil, ErrInvalidPermissionSyntax
		}
		p.Action = g.Params["action"]
		for _, act := range p.Action {
			if act != "read" && act != "manage" {
				return nil, ErrInvalidPermissionSyntax
			}
		}
	case "blob":
		for k, _ := range g.Params {
			if !(k == "accept") {
				return nil, fmt.Errorf("%w: unexpected param: %s", ErrInvalidPermissionSyntax, k)
			}
		}
		if g.Params.Has("accept") {
			if g.Positional != "" {
				return nil, ErrInvalidPermissionSyntax
			}
			p.Accept = g.Params["accept"]
		}
		if g.Positional != "" {
			p.Accept = []string{g.Positional}
		}
		if len(p.Accept) == 0 {
			return nil, ErrInvalidPermissionSyntax
		}
		for _, acc := range p.Accept {
			if !validBlobAccept(acc) {
				return nil, ErrInvalidPermissionSyntax
			}
		}
	case "identity":
		for k, _ := range g.Params {
			if !(k == "attr") {
				return nil, fmt.Errorf("%w: unexpected param: %s", ErrInvalidPermissionSyntax, k)
			}
		}
		if g.Params.Has("attr") {
			if g.Positional != "" || len(g.Params["attr"]) != 1 {
				return nil, ErrInvalidPermissionSyntax
			}
			p.Attribute = g.Params.Get("attr")
		}
		if g.Positional != "" {
			p.Attribute = g.Positional
		}
		if p.Attribute != "*" && p.Attribute != "handle" {
			return nil, ErrInvalidPermissionSyntax
		}
	case "include":
		for k, _ := range g.Params {
			if !(k == "nsid" || k == "aud") {
				return nil, fmt.Errorf("%w: unexpected param: %s", ErrInvalidPermissionSyntax, k)
			}
		}
		if g.Params.Has("nsid") {
			if g.Positional != "" || len(g.Params["nsid"]) != 1 {
				return nil, ErrInvalidPermissionSyntax
			}
			p.NSID = g.Params.Get("nsid")
		}
		if g.Positional != "" {
			p.NSID = g.Positional
		}
		_, err := syntax.ParseNSID(p.NSID)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidPermissionSyntax, err)
		}
		if g.Params.Has("aud") && (len(g.Params["aud"]) != 1 || g.Params.Get("aud") == "") {
			return nil, ErrInvalidPermissionSyntax
		}
		p.Audience = g.Params.Get("aud")
		if p.Audience != "" && p.Audience != "*" && !validServiceRef(p.Audience) {
			return nil, ErrInvalidPermissionSyntax
		}
		// TODO: possibly other params in the future...
	case "repo":
		for k, _ := range g.Params {
			if !(k == "collection" || k == "action") {
				return nil, fmt.Errorf("%w: unexpected param: %s", ErrInvalidPermissionSyntax, k)
			}
		}
		if g.Params.Has("collection") {
			if g.Positional != "" {
				return nil, ErrInvalidPermissionSyntax
			}
			p.Collections = g.Params["collection"]
		}
		if g.Positional != "" {
			p.Collections = []string{g.Positional}
		}
		if len(p.Collections) == 0 {
			return nil, ErrInvalidPermissionSyntax
		}
		for _, coll := range p.Collections {
			if coll == "*" {
				continue
			}
			_, err := syntax.ParseNSID(coll)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", ErrInvalidPermissionSyntax, err)
			}
		}
		p.Action = g.Params["action"]
		for _, act := range p.Action {
			if act != "create" && act != "update" && act != "delete" {
				return nil, ErrInvalidPermissionSyntax
			}
		}
	case "rpc":
		for k, _ := range g.Params {
			if !(k == "lxm" || k == "aud") {
				return nil, fmt.Errorf("%w: unexpected param: %s", ErrInvalidPermissionSyntax, k)
			}
		}
		if g.Params.Has("lxm") {
			if g.Positional != "" {
				return nil, ErrInvalidPermissionSyntax
			}
			p.Endpoints = g.Params["lxm"]
		}
		if g.Positional != "" {
			p.Endpoints = []string{g.Positional}
		}
		if len(p.Endpoints) == 0 {
			return nil, ErrInvalidPermissionSyntax
		}
		if len(g.Params["aud"]) != 1 {
			return nil, ErrInvalidPermissionSyntax
		}
		p.Audience = g.Params.Get("aud")
		for _, nsid := range p.Endpoints {
			if nsid == "*" {
				if p.Audience == "*" {
					return nil, ErrInvalidPermissionSyntax
				}
				continue
			}
			_, err := syntax.ParseNSID(nsid)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", ErrInvalidPermissionSyntax, err)
			}
		}
		if p.Audience != "*" && !validServiceRef(p.Audience) {
			return nil, ErrInvalidPermissionSyntax
		}
	default:
		return nil, ErrUnknownScope
	}
	return &p, nil
}
