# One User across Organizations

A person has one User, with one login, and a separate Membership in each Organization, because the
same person can work for several Organizations and should not manage duplicate credentials. Name,
job title, and roles live in the Membership, so no Organization can learn that a person belongs to
another or see what they do there.

## Consequences

- Password policy is platform-wide, because one password serves every Organization.
- An Organization Admin can suspend or end a Membership, but never change the User's login.
- Invitations behave identically for new and existing email addresses.
