import { redirect } from "next/navigation";
import { auth, signIn } from "@/lib/auth";
import { env } from "@/lib/env";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui/card";
import { publicEnv } from "@/lib/env";

export default async function SignIn({
  searchParams,
}: {
  searchParams: Promise<{ from?: string }>;
}) {
  const session = await auth();
  if (session) redirect("/noc");
  const { from } = await searchParams;
  const callback = from && from.startsWith("/") ? from : "/noc";
  const idpReady = Boolean(env.AUTH_KEYCLOAK_ISSUER);

  return (
    <div className="grid min-h-svh place-items-center bg-background p-6">
      <Card className="w-full max-w-md">
        <CardHeader className="space-y-2 text-center">
          <CardTitle className="text-xl">{publicEnv.appName}</CardTitle>
          <CardDescription>Operator-grade BSS/OSS portal</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          {idpReady ? (
            <form
              action={async () => {
                "use server";
                await signIn("keycloak", { redirectTo: callback });
              }}
            >
              <Button type="submit" className="w-full">
                Sign in with Keycloak
              </Button>
            </form>
          ) : (
            <div className="rounded-md border border-dashed p-4 text-sm">
              <p className="font-medium">No IdP configured</p>
              <p className="mt-1 text-muted-foreground">
                Set <code className="font-mono">AUTH_KEYCLOAK_ISSUER</code>,{" "}
                <code className="font-mono">AUTH_KEYCLOAK_ID</code>, and{" "}
                <code className="font-mono">AUTH_KEYCLOAK_SECRET</code> in <code>.env.local</code>{" "}
                to enable sign-in. See <code>.env.example</code>.
              </p>
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  );
}
