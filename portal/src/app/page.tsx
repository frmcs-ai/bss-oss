import { redirect } from "next/navigation";

export default function Root() {
  // The portal has no public home — go straight to NOC.
  redirect("/noc");
}
