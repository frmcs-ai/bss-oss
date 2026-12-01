import NextAuth, { type DefaultSession } from "next-auth";
import Keycloak from "next-auth/providers/keycloak";
import { env } from "@/lib/env";

declare module "next-auth" {
  interface Session {
    accessToken?: string;
    roles: string[];
    user: { id: string; name?: string | null; email?: string | null } & DefaultSession["user"];
  }
}

type OperatorToken = { accessToken?: string; roles?: string[]; sub?: string };

const providers = env.AUTH_KEYCLOAK_ISSUER
  ? [
      Keycloak({
        clientId: env.AUTH_KEYCLOAK_ID ?? "mmt-portal",
        clientSecret: env.AUTH_KEYCLOAK_SECRET ?? "",
        issuer: env.AUTH_KEYCLOAK_ISSUER,
      }),
    ]
  : [];

export const { handlers, auth, signIn, signOut } = NextAuth({
  trustHost: true,
  providers,
  session: { strategy: "jwt", maxAge: 60 * 60 * 8 },
  callbacks: {
    async jwt({ token, account, profile }) {
      const operatorToken = token as typeof token & OperatorToken;
      if (account?.access_token) {
        operatorToken.accessToken = account.access_token;
      }
      // Keycloak puts realm roles in `realm_access.roles` and client
      // roles in `resource_access.<clientId>.roles`. Merge both.
      if (profile) {
        const realmRoles =
          (profile as { realm_access?: { roles?: string[] } }).realm_access?.roles ?? [];
        const resourceAccess =
          (profile as { resource_access?: Record<string, { roles?: string[] }> }).resource_access ??
          {};
        const clientRoles = Object.values(resourceAccess).flatMap((r) => r.roles ?? []);
        const all = new Set<string>([...realmRoles, ...clientRoles]);
        operatorToken.roles = Array.from(all);
      }
      return operatorToken;
    },
    async session({ session, token }) {
      const operatorToken = token as typeof token & OperatorToken;
      session.accessToken = operatorToken.accessToken;
      session.roles = operatorToken.roles ?? [];
      if (operatorToken.sub) session.user.id = operatorToken.sub;
      return session;
    },
  },
  pages: { signIn: "/sign-in" },
});
