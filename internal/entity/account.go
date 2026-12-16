// Package entity contains rental entities and rules independent of storage and transport.
package entity

const (
	RoleAdmin    = "ADMIN"
	RoleTenant   = "TENANT"
	RoleLandlord = "LANDLORD"
)

type Actor struct {
	ID   int64  `json:"id"`
	Role string `json:"role"`
}

type User struct {
	Actor
	FullName string `json:"full_name"`
	Email    string `json:"email"`
	Blocked  bool   `json:"blocked"`
}

func (a Actor) IsParticipant() bool {
	return a.ID > 0 && (a.Role == RoleLandlord || a.Role == RoleTenant)
}

func (a Actor) IsParty(landlordID, tenantID int64) bool {
	return a.ID > 0 && (a.Role == RoleLandlord && a.ID == landlordID || a.Role == RoleTenant && a.ID == tenantID)
}
