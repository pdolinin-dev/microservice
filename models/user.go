package models

import (
	"errors"
	"net/mail"
	"strings"
)

var (
	ErrInvalidName  = errors.New("name must not be empty")
	ErrInvalidEmail = errors.New("email must be a valid email address")
)

type User struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type UserInput struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (input UserInput) Validated() (UserInput, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Email = strings.TrimSpace(input.Email)

	if input.Name == "" {
		return UserInput{}, ErrInvalidName
	}

	address, err := mail.ParseAddress(input.Email)
	if err != nil || address.Address != input.Email {
		return UserInput{}, ErrInvalidEmail
	}

	return input, nil
}
