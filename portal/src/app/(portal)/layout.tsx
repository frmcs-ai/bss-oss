import { redirect } from "next/navigation";
import { auth } from "@/lib/auth";
import { AppSidebar } from "@/components/shell/app-sidebar";
import { AppHeader } from "@/components/shell/app-header";

export default async function PortalLayout({ children }: { children: React.ReactNode }) {
  const session = await auth();
  if (!session) redirect("/sign-in");

  const roles = session.roles ?? [];

  return (
    <div className="flex min-h-svh">
      <AppSidebar roles={roles} />
      <div className="flex min-w-0 flex-1 flex-col">
        <AppHeader user={{ name: session.user.name, email: session.user.email }} roles={roles} />
        <main id="main" className="flex-1 bg-background p-4 md:p-6 lg:p-8">
          {children}
        </main>
      </div>
    </div>
  );
}
