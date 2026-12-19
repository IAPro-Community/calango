-- One approval per intent inside a run. The same normalized action and target must
-- never become a second approval (and a second external effect) in the same run.
CREATE INDEX approvals_run_digest_idx ON approvals(run_id, action_digest, target);