-- AI models (Phase D, step Da, 5 Dec 2026): which Groq model each AI job uses, chosen in Settings, AI bots, from
-- Groq's live list. One row per job; no row means the job's default model (set in the code next to the job). A model
-- is checked against Groq's list and tried once before it is saved, so a saved model worked when it was chosen.

-- +goose Up
CREATE TABLE admin.ai_models (
  purpose    text PRIMARY KEY CHECK (purpose IN ('writing', 'bill_reading')),
  model      text NOT NULL CHECK (model ~ '^[A-Za-z0-9._/:-]{1,100}$'),
  updated_by uuid REFERENCES admin.staff_users (id) ON DELETE SET NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE admin.ai_models;
