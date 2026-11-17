export type PasswordRule = { id: "length" | "email"; label: string; met: boolean };

export const PASSWORD_MIN = 12;
export const PASSWORD_MAX = 128;

/** The first part of an email, before the @, lower case. */
export function emailLocalPart(email: string): string {
  return email.split("@")[0]?.trim().toLowerCase() ?? "";
}

/**
 * The same rules the server enforces: 12 to 128 characters, and not containing
 * the first part of your email. Shown live while choosing a password.
 */
export function checkPassword(password: string, email: string): PasswordRule[] {
  const local = emailLocalPart(email);
  // Counted by character like the server, so an emoji counts once, not twice.
  const length = [...password].length;
  return [
    { id: "length", label: `${PASSWORD_MIN} to ${PASSWORD_MAX} characters`, met: length >= PASSWORD_MIN && length <= PASSWORD_MAX },
    {
      id: "email",
      label: "Does not contain the first part of your email",
      met: password.length > 0 && (local === "" || !password.toLowerCase().includes(local)),
    },
  ];
}

export function passwordAcceptable(password: string, email: string): boolean {
  return checkPassword(password, email).every((r) => r.met);
}
