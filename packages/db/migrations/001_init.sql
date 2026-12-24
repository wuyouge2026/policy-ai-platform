CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE IF NOT EXISTS reg_sources (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  name VARCHAR(128) NOT NULL,
  domain VARCHAR(32) NOT NULL CHECK (domain IN ('data_security', 'ai_governance', 'cybersecurity', 'transportation')),
  entry_url TEXT NOT NULL,
  parser_template VARCHAR(64) NOT NULL,
  cron_expr VARCHAR(64) NOT NULL DEFAULT '0 2 * * *',
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  last_status VARCHAR(24),
  last_run_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS reg_documents (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id UUID NULL,
  source_id UUID NULL REFERENCES reg_sources(id),
  doc_no VARCHAR(128) NOT NULL DEFAULT '',
  title TEXT NOT NULL,
  domain VARCHAR(32) NOT NULL CHECK (domain IN ('data_security', 'ai_governance', 'cybersecurity', 'transportation')),
  authority VARCHAR(128) NOT NULL,
  hierarchy_level SMALLINT NOT NULL,
  status VARCHAR(24) NOT NULL CHECK (status IN ('draft_consultation', 'effective', 'upcoming', 'repealed')),
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (doc_no, authority)
);

CREATE TABLE IF NOT EXISTS reg_versions (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  document_id UUID NOT NULL REFERENCES reg_documents(id) ON DELETE CASCADE,
  version_tag VARCHAR(32) NOT NULL,
  effective_date DATE NULL,
  raw_object_key TEXT NOT NULL,
  content_hash CHAR(64) NOT NULL,
  is_current BOOLEAN NOT NULL DEFAULT FALSE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  UNIQUE (document_id, content_hash)
);

CREATE TABLE IF NOT EXISTS reg_clauses (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  version_id UUID NOT NULL REFERENCES reg_versions(id) ON DELETE CASCADE,
  parent_id UUID NULL REFERENCES reg_clauses(id),
  clause_path VARCHAR(64) NOT NULL,
  sort_order INT NOT NULL,
  body_text TEXT NOT NULL,
  elements_json JSONB NOT NULL DEFAULT '{}'::jsonb,
  embedding vector(1536) NULL
);

CREATE TABLE IF NOT EXISTS clause_diffs (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  old_version_id UUID NOT NULL REFERENCES reg_versions(id),
  new_version_id UUID NOT NULL REFERENCES reg_versions(id),
  old_clause_id UUID NULL REFERENCES reg_clauses(id),
  new_clause_id UUID NULL REFERENCES reg_clauses(id),
  change_type VARCHAR(24) NOT NULL CHECK (change_type IN ('added', 'modified', 'deleted', 'renumbered', 'unchanged')),
  diff_tokens JSONB NOT NULL DEFAULT '[]'::jsonb,
  impact_summary TEXT NOT NULL DEFAULT '',
  confidence NUMERIC(3,2) NOT NULL CHECK (confidence >= 0 AND confidence <= 1)
);

CREATE TABLE IF NOT EXISTS industry_standards (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  std_no VARCHAR(64) NOT NULL UNIQUE,
  title TEXT NOT NULL,
  std_type VARCHAR(24) NOT NULL CHECK (std_type IN ('GB', 'GB/T', 'industry', 'group')),
  domain VARCHAR(32) NOT NULL,
  status VARCHAR(24) NOT NULL,
  summary TEXT NOT NULL DEFAULT '',
  embedding vector(1536) NULL
);

CREATE TABLE IF NOT EXISTS clause_standard_links (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  clause_id UUID NOT NULL REFERENCES reg_clauses(id) ON DELETE CASCADE,
  standard_id UUID NOT NULL REFERENCES industry_standards(id) ON DELETE CASCADE,
  relation_type VARCHAR(32) NOT NULL CHECK (relation_type IN ('mandatory_basis', 'implementation_guide', 'test_method')),
  score NUMERIC(3,2) NOT NULL CHECK (score >= 0 AND score <= 1),
  verified_by UUID NULL,
  UNIQUE (clause_id, standard_id)
);

CREATE TABLE IF NOT EXISTS doc_artifacts (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id UUID NOT NULL,
  source_version_id UUID NOT NULL REFERENCES reg_versions(id),
  artifact_type VARCHAR(24) NOT NULL CHECK (artifact_type IN ('interpretation', 'guide', 'checklist')),
  content_md TEXT NOT NULL DEFAULT '',
  status VARCHAR(24) NOT NULL CHECK (status IN ('draft', 'in_review', 'published')),
  trace_id VARCHAR(64) NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS checklist_items (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id UUID NOT NULL,
  artifact_id UUID NOT NULL REFERENCES doc_artifacts(id) ON DELETE CASCADE,
  clause_id UUID NOT NULL REFERENCES reg_clauses(id),
  requirement TEXT NOT NULL,
  evidence_spec TEXT NOT NULL,
  owner_dept VARCHAR(64) NOT NULL,
  risk_level VARCHAR(16) NOT NULL CHECK (risk_level IN ('high', 'medium', 'low')),
  status VARCHAR(24) NOT NULL CHECK (status IN ('open', 'pending_approval', 'approved', 'rejected')),
  due_date DATE NULL
);
