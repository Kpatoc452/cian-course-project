package httpapi

func (rt *router) registerAdmin() {
	rt.route("POST", "/users", create(rt.users.Create))
	rt.route("GET", "/users", list(rt.users.Users))
	rt.route("PATCH", "/users/{id}", update(rt.users.Block))
	rt.route("GET", "/audit", list(rt.users.Audit))
}
