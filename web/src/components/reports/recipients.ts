export function validateAddress(value: string): string | null {
  return /^[^\s@<>]+@[^\s@<>]+\.[^\s@<>]+$/.test(value.trim()) ? null : 'Enter an email address'
}
