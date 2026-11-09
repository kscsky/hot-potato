import { redirect } from "next/navigation";

export default function NewWorkspaceRedirect() {
  redirect("/account");
}
