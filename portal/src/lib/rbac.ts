import type { Persona } from "@/lib/personas";

/**
 * `admin` is super; everything else is checked against the persona's
 * declared roles. We compare on string equality — keep role names in
 * sync with the Keycloak realm.
 */
export function canAccessPersona(roles: readonly string[], persona: Persona) {
  if (roles.includes("admin")) return true;
  return persona.roles.some((r) => roles.includes(r));
}

export function hasAnyRole(roles: readonly string[], required: readonly string[]) {
  if (roles.includes("admin")) return true;
  return required.some((r) => roles.includes(r));
}
