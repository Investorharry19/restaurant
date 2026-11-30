import type { Metadata } from "next";
import { StaffLogin } from "./staff-login";

export const metadata: Metadata = {
  title: "Staff sign in",
  description: "Sign in to your restaurant workspace.",
};

export default function StaffLoginPage() {
  return <StaffLogin />;
}
