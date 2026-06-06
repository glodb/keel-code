package jsonmodels

import "keel-code/models/keelmodels"

// --- request types ---

type RegisterRequest struct {
	Name     string `json:"name"     validate:"required" field:"name"`
	Email    string `json:"email"    validate:"required,email" field:"email"`
	Password string `json:"password" validate:"required,min=6" field:"password"`
}

type LoginRequest struct {
	Email    string `json:"email"    validate:"required,email" field:"email"`
	Password string `json:"password" validate:"required" field:"password"`
}

// --- response types ---

type LoginResponse struct {
	Token string             `json:"token"`
	User  keelmodels.UserInfo `json:"user"`
}
