-- A teacher adds a student by email as an invitation: the student accepts or declines it in the
-- ЛК, and only an accepted one puts them on the roster (and on the course of an LMS-linked class).
-- Until then the teacher sees nothing but the email they typed, so the class is no way to read
-- someone's profile, and the answer to the teacher is the same whether the email is in the LMS.
-- email is stored as typed (trimmed, lower case), not as a user id: the student's invitations are
-- the pending rows for their current LMS email, so one sent before they signed up still reaches
-- them. A pending row stops counting after the invitation lifetime (classes.memberInvitationDays)
-- and is marked expired when the same email is invited again. Rows stay as the record.
CREATE TABLE IF NOT EXISTS class_member_invitations (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  class_id UUID NOT NULL REFERENCES class_invites (id) ON DELETE CASCADE,
  email TEXT NOT NULL,
  invited_by TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  status TEXT NOT NULL DEFAULT 'pending',
  responded_at TIMESTAMPTZ NULL,
  -- Who closed it: the student (accepted/declined) or a teacher (cancelled).
  responded_by TEXT NULL,
  CONSTRAINT class_member_invitations_email_norm CHECK (email = lower(btrim(email)) AND length(email) > 0),
  CONSTRAINT class_member_invitations_status CHECK (status IN ('pending', 'accepted', 'declined', 'cancelled', 'expired'))
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_class_member_invitations_pending
  ON class_member_invitations (class_id, email)
  WHERE status = 'pending';

CREATE INDEX IF NOT EXISTS idx_class_member_invitations_email
  ON class_member_invitations (email, created_at)
  WHERE status = 'pending';

-- The daily limit counts a teacher's invitations of the last 24 hours.
CREATE INDEX IF NOT EXISTS idx_class_member_invitations_sender
  ON class_member_invitations (invited_by, created_at);
