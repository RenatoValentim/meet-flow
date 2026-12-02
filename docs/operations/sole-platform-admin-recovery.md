# Recovering a sole Platform Admin

When only one Platform Admin exists and they lose their second factor, no other Platform Admin can
authorize the recovery, and the application offers no way around that (PRIV-7). Recovery happens
outside the application, through this procedure.

## Preconditions

1. nicfilms authorizes the recovery in writing, signed by someone other than the Platform Admin
   being recovered. File the authorization with the date, the Platform Admin's email, and the reason.
2. Two people take part: the operator who runs the steps and a witness who checks each one.

## Steps

1. Confirm the identity of the Platform Admin through a channel other than their email.
2. On the server, stop nothing; open a database session as the migration owner.
3. Remove the lost Platform Admin's second factor and sessions in one transaction:

   ```sql
   BEGIN;
   DELETE FROM sessions WHERE user_id = (SELECT id FROM users WHERE email = '<email>');
   DELETE FROM login_attempts WHERE user_id = (SELECT id FROM users WHERE email = '<email>');
   DELETE FROM platform_admins WHERE user_id = (SELECT id FROM users WHERE email = '<email>');
   COMMIT;
   ```

4. Run `meet-flow create-first-platform-admin <new email>` with a new password on stdin. The command
   refuses to run while another Platform Admin exists, so step 3 must remove the old one first. Use
   a new email; the old User stays as an ordinary, Dormant login.
5. The new Platform Admin enrols the authenticator app shown by the command and logs in.
6. The new Platform Admin immediately invites a second Platform Admin through the application, so
   the next recovery can be authorized inside it.

## Audit

Record in the operations log: the written authorization, the operator, the witness, the time of
each step, and the old and new emails. Keep it with the deployment records. The application's own
Audit Records show the new Platform Admin's first actions from then on.
