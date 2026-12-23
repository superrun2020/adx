
/*!40101 SET @OLD_CHARACTER_SET_CLIENT=@@CHARACTER_SET_CLIENT */;
/*!40101 SET @OLD_CHARACTER_SET_RESULTS=@@CHARACTER_SET_RESULTS */;
/*!40101 SET @OLD_COLLATION_CONNECTION=@@COLLATION_CONNECTION */;
/*!50503 SET NAMES utf8mb4 */;
/*!40103 SET @OLD_TIME_ZONE=@@TIME_ZONE */;
/*!40103 SET TIME_ZONE='+00:00' */;
/*!40014 SET @OLD_UNIQUE_CHECKS=@@UNIQUE_CHECKS, UNIQUE_CHECKS=0 */;
/*!40014 SET @OLD_FOREIGN_KEY_CHECKS=@@FOREIGN_KEY_CHECKS, FOREIGN_KEY_CHECKS=0 */;
/*!40101 SET @OLD_SQL_MODE=@@SQL_MODE, SQL_MODE='NO_AUTO_VALUE_ON_ZERO' */;
/*!40111 SET @OLD_SQL_NOTES=@@SQL_NOTES, SQL_NOTES=0 */;
DROP TABLE IF EXISTS `_adx_migration_position`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `_adx_migration_position` (
  `id` int NOT NULL,
  `seq` bigint NOT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `ad_unit_creation_rules`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `ad_unit_creation_rules` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `name` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `subdomains_json` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `inventory_types_json` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `sizes_json` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `created_by` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `ad_unit_domains`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `ad_unit_domains` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `ad_unit` varchar(512) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  `domain` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `created_by` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `updated_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_ad_unit_domains_1` (`ad_unit`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `adx_monthly_bill_links`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `adx_monthly_bill_links` (
  `bill_id` bigint NOT NULL,
  `domain` varchar(253) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  `channel_id` bigint NOT NULL,
  `channel_name` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `share_percent` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `gross` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `upstream` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `payout` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `payout_usd` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  PRIMARY KEY (`bill_id`,`domain`),
  KEY `adx_billing_channel` (`channel_id`,`bill_id`),
  CONSTRAINT `adx_monthly_bill_links_ibfk_1` FOREIGN KEY (`bill_id`) REFERENCES `adx_monthly_bills` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `adx_monthly_bills`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `adx_monthly_bills` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `bill_month` varchar(7) COLLATE utf8mb4_0900_bin NOT NULL,
  `gam_account_id` bigint NOT NULL,
  `network_code` varchar(64) COLLATE utf8mb4_0900_bin NOT NULL,
  `gam_account_name` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `settlement_account` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `currency` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `settlement_date` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `fx_rate` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `gross` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `upstream` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `upstream_percent` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `revision` bigint NOT NULL DEFAULT '1',
  `updated_by` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `updated_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_adx_monthly_bills_1` (`bill_month`,`network_code`)
) ENGINE=InnoDB AUTO_INCREMENT=3 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `adx_channel_monthly_bills`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `adx_channel_monthly_bills` (
  `channel_id` bigint NOT NULL,
  `bill_month` varchar(7) COLLATE utf8mb4_0900_bin NOT NULL,
  `status` varchar(32) COLLATE utf8mb4_0900_bin NOT NULL,
    payout_currency VARCHAR(3) NOT NULL,
    payout_amount VARCHAR(64) NOT NULL,
    payout_usd VARCHAR(64) DEFAULT NULL,
  `dispatched_by` varchar(320) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT '',
  `dispatched_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `invoice_file_name` varchar(255) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT '',
  `invoice_content_type` varchar(100) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT '',
  `invoice_sha256` char(64) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT '',
  `invoice_data` mediumblob,
  `invoice_uploaded_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `paid_by` varchar(320) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT '',
  `paid_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `proof_file_name` varchar(255) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT '',
  `proof_content_type` varchar(100) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT '',
  `proof_sha256` char(64) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT '',
  `proof_data` mediumblob,
  `proof_uploaded_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `updated_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`channel_id`,`bill_month`),
  CONSTRAINT `adx_channel_monthly_bills_channel_fk` FOREIGN KEY (`channel_id`) REFERENCES `channels` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `adx_storage_state`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `adx_storage_state` (
  `id` int NOT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `adx_unit_daily`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `adx_unit_daily` (
  `report_date` varchar(10) COLLATE utf8mb4_0900_bin NOT NULL,
  `source_file` varchar(512) COLLATE utf8mb4_0900_bin NOT NULL,
  `account` varchar(512) COLLATE utf8mb4_0900_bin NOT NULL,
  `ad_unit` varchar(512) COLLATE utf8mb4_0900_bin NOT NULL,
  `domain` varchar(253) COLLATE utf8mb4_0900_bin NOT NULL,
  `channel_id` bigint NOT NULL,
  `revenue` double NOT NULL,
  `requests` bigint NOT NULL,
  `matched_requests` bigint NOT NULL,
  `impressions` bigint NOT NULL,
  `clicks` bigint NOT NULL,
  KEY `unit_days` (`report_date`),
  KEY `channel_id` (`channel_id`),
  CONSTRAINT `adx_unit_daily_ibfk_1` FOREIGN KEY (`channel_id`) REFERENCES `channels` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `audit_logs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `audit_logs` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `actor_email` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `action` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `target_type` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `target_id` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `detail` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `ip` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`id`)
) ENGINE=InnoDB AUTO_INCREMENT=382 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `bot_report_deliveries`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `bot_report_deliveries` (
  `report_date` varchar(10) COLLATE utf8mb4_0900_bin NOT NULL,
  `status` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'pending'),
  `attempts` bigint NOT NULL DEFAULT '0',
  `last_attempt_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `sent_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `error` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  PRIMARY KEY (`report_date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `bot_report_settings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `bot_report_settings` (
  `id` bigint NOT NULL,
  `enabled` bigint NOT NULL DEFAULT '0',
  `webhook_ciphertext` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `updated_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`id`),
  CONSTRAINT `bot_report_settings_chk_1` CHECK ((`id` = 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `channel_contract_email_codes`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `channel_contract_email_codes` (
  `user_id` bigint NOT NULL,
  `email` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `contract_hash` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `code_hash` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `expires_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL,
  `sent_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL,
  `attempts` bigint NOT NULL DEFAULT '0',
  `consumed_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  PRIMARY KEY (`user_id`),
  CONSTRAINT `channel_contract_email_codes_ibfk_1` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `channel_contract_mail_deliveries`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `channel_contract_mail_deliveries` (
  `registration_id` bigint NOT NULL,
  `purpose` varchar(32) COLLATE utf8mb4_0900_bin NOT NULL,
  `recipient` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `status` varchar(32) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT 'pending',
  `attempts` bigint NOT NULL DEFAULT '0',
  `last_attempt_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `sent_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `last_error` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  PRIMARY KEY (`registration_id`,`purpose`),
  KEY `idx_channel_contract_mail_pending` (`status`,`last_attempt_at`),
  CONSTRAINT `channel_contract_mail_deliveries_ibfk_1` FOREIGN KEY (`registration_id`) REFERENCES `channel_registrations` (`id`) ON DELETE CASCADE,
  CONSTRAINT `channel_contract_mail_deliveries_chk_1` CHECK ((`purpose` in (_utf8mb4'channel',_utf8mb4'party_a'))),
  CONSTRAINT `channel_contract_mail_deliveries_chk_2` CHECK ((`status` in (_utf8mb4'pending',_utf8mb4'sending',_utf8mb4'failed',_utf8mb4'sent')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `channel_domain_share_rules`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `channel_domain_share_rules` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `upstream_account_id` bigint NOT NULL,
  `channel_id` bigint NOT NULL,
  `domain` varchar(253) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  `share_percent` double NOT NULL,
  `effective_from` varchar(10) COLLATE utf8mb4_0900_bin NOT NULL,
  `created_by` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_channel_domain_share_rules_1` (`upstream_account_id`,`channel_id`,`domain`,`effective_from`),
  KEY `channel_id` (`channel_id`),
  CONSTRAINT `channel_domain_share_rules_ibfk_1` FOREIGN KEY (`channel_id`) REFERENCES `channels` (`id`) ON DELETE CASCADE,
  CONSTRAINT `channel_domain_share_rules_ibfk_2` FOREIGN KEY (`upstream_account_id`) REFERENCES `upstream_accounts` (`id`) ON DELETE CASCADE,
  CONSTRAINT `channel_domain_share_rules_chk_1` CHECK ((`share_percent` between 0 and 100))
) ENGINE=InnoDB AUTO_INCREMENT=3 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `channel_domains`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `channel_domains` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `channel_id` bigint NOT NULL,
  `domain` varchar(253) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `gam_account_id` bigint DEFAULT NULL,
  `adx_txt` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_channel_domains_1` (`domain`),
  KEY `channel_id` (`channel_id`),
  CONSTRAINT `channel_domains_ibfk_1` FOREIGN KEY (`channel_id`) REFERENCES `channels` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `channel_registration_contracts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `channel_registration_contracts` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `registration_id` bigint NOT NULL,
  `version` varchar(128) COLLATE utf8mb4_0900_bin NOT NULL,
  `contract_text` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `contract_hash` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `signer_name` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `signer_title` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `signer_email` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `signature_data` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `signature_hash` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `signed_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL,
  `signer_ip` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `user_agent` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `counter_signer` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `countersigned_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `counter_signer_title` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `counter_signature_data` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `counter_signature_hash` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `signed_pdf` longblob,
  `signed_pdf_sha256` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `signed_pdf_created_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_channel_registration_contracts_1` (`registration_id`,`version`),
  CONSTRAINT `channel_registration_contracts_ibfk_1` FOREIGN KEY (`registration_id`) REFERENCES `channel_registrations` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=4 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `channel_registration_domains`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `channel_registration_domains` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `registration_id` bigint NOT NULL,
  `domain` varchar(253) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  `adx_txt` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `channel_id` bigint DEFAULT NULL,
  `gam_account_id` bigint DEFAULT NULL,
  `status` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'pending'),
  `approved_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_channel_registration_domains_1` (`registration_id`,`domain`),
  KEY `idx_channel_registration_domains_owner` (`channel_id`,`domain`),
  CONSTRAINT `channel_registration_domains_ibfk_1` FOREIGN KEY (`channel_id`) REFERENCES `channels` (`id`) ON DELETE SET NULL,
  CONSTRAINT `channel_registration_domains_ibfk_2` FOREIGN KEY (`registration_id`) REFERENCES `channel_registrations` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `channel_registrations`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `channel_registrations` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `user_id` bigint NOT NULL,
  `company_name` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `contact_name` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `registration_number` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `country` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `registered_address` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `organization_email` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `phone` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `status` varchar(32) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT 'signed',
  `channel_id` bigint DEFAULT NULL,
  `reviewer_id` bigint DEFAULT NULL,
  `reviewer_signature` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `reviewed_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `review_note` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `updated_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_channel_registrations_1` (`user_id`),
  KEY `idx_channel_registration_status` (`status`,`created_at`),
  KEY `reviewer_id` (`reviewer_id`),
  KEY `channel_id` (`channel_id`),
  CONSTRAINT `channel_registrations_ibfk_1` FOREIGN KEY (`reviewer_id`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `channel_registrations_ibfk_2` FOREIGN KEY (`channel_id`) REFERENCES `channels` (`id`) ON DELETE SET NULL,
  CONSTRAINT `channel_registrations_ibfk_3` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE,
  CONSTRAINT `channel_registrations_chk_1` CHECK ((`status` in (_utf8mb4'signed',_utf8mb4'approved',_utf8mb4'rejected')))
) ENGINE=InnoDB AUTO_INCREMENT=4 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `channel_share_rules`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `channel_share_rules` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `channel_id` bigint NOT NULL,
  `scope_type` varchar(32) COLLATE utf8mb4_0900_bin NOT NULL,
  `scope_value` varchar(512) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  `share_percent` double NOT NULL,
  `effective_from` varchar(10) COLLATE utf8mb4_0900_bin NOT NULL,
  `created_by` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_channel_share_rules_1` (`channel_id`,`scope_type`,`scope_value`,`effective_from`),
  CONSTRAINT `channel_share_rules_ibfk_1` FOREIGN KEY (`channel_id`) REFERENCES `channels` (`id`) ON DELETE CASCADE,
  CONSTRAINT `channel_share_rules_chk_1` CHECK ((`scope_type` in (_utf8mb4'account',_utf8mb4'ad_unit'))),
  CONSTRAINT `channel_share_rules_chk_2` CHECK ((`share_percent` between 0 and 100))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `channel_share_versions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `channel_share_versions` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `channel_id` bigint NOT NULL,
  `share_percent` double NOT NULL,
  `effective_from` varchar(10) COLLATE utf8mb4_0900_bin NOT NULL,
  `created_by` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_channel_share_versions_1` (`channel_id`,`effective_from`),
  CONSTRAINT `channel_share_versions_ibfk_1` FOREIGN KEY (`channel_id`) REFERENCES `channels` (`id`) ON DELETE CASCADE,
  CONSTRAINT `channel_share_versions_chk_1` CHECK ((`share_percent` between 0 and 100))
) ENGINE=InnoDB AUTO_INCREMENT=210 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `channels`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `channels` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `name` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `email` varchar(320) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  `share_percent` double NOT NULL DEFAULT '100',
  `status` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'active'),
  `api_secret_hash` longtext COLLATE utf8mb4_0900_bin,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `updated_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `api_secret_ciphertext` longtext COLLATE utf8mb4_0900_bin,
  `internal_only` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_channels_1` (`email`),
  CONSTRAINT `channels_chk_1` CHECK ((`share_percent` between 0 and 100))
) ENGINE=InnoDB AUTO_INCREMENT=5 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `contract_signature_templates`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `contract_signature_templates` (
  `id` bigint NOT NULL,
  `signer_name` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `signer_title` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `signature_data` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `signature_hash` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `updated_by` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `updated_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`id`),
  CONSTRAINT `contract_signature_templates_chk_1` CHECK ((`id` = 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
CREATE TABLE IF NOT EXISTS coverage_period_runs (
 soap_account_id BIGINT NOT NULL, cadence VARCHAR(20) NOT NULL, period_end CHAR(10) NOT NULL,
 status VARCHAR(20) NOT NULL DEFAULT 'waiting', last_attempt_at VARCHAR(40) NOT NULL, detail TEXT NOT NULL,
 PRIMARY KEY(soap_account_id,cadence,period_end)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
CREATE TABLE IF NOT EXISTS coverage_period_alerts (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, soap_account_id BIGINT NOT NULL,
 cadence VARCHAR(20) NOT NULL, period_start CHAR(10) NOT NULL, report_date CHAR(10) NOT NULL,
 baseline_start CHAR(10) NOT NULL, baseline_end CHAR(10) NOT NULL, domain VARCHAR(253) NOT NULL, channel_id BIGINT NOT NULL,
 baseline_requests BIGINT NOT NULL, baseline_matched BIGINT NOT NULL,
 current_requests BIGINT NOT NULL, current_matched BIGINT NOT NULL,
 status VARCHAR(30) NOT NULL DEFAULT 'pending', attempts BIGINT NOT NULL DEFAULT 0,
 last_attempt_at VARCHAR(40), sent_at VARCHAR(40), error TEXT NOT NULL, created_at VARCHAR(40) NOT NULL,
 UNIQUE KEY coverage_period_domain(soap_account_id,cadence,report_date,domain),
 KEY idx_coverage_period_channel(soap_account_id,domain,id),
 CONSTRAINT coverage_period_account FOREIGN KEY(soap_account_id) REFERENCES soap_accounts(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
CREATE TABLE IF NOT EXISTS coverage_unit_alerts (
 id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY, soap_account_id BIGINT NOT NULL,
 cadence VARCHAR(20) NOT NULL, period_start CHAR(16) NOT NULL, period_end CHAR(16) NOT NULL, report_date CHAR(10) NOT NULL,
 baseline_start CHAR(16) NOT NULL, baseline_end CHAR(16) NOT NULL, domain VARCHAR(253) NOT NULL,
 ad_unit_id VARCHAR(128) NOT NULL DEFAULT '', ad_unit VARCHAR(255) NOT NULL DEFAULT '', channel_id BIGINT NOT NULL,
 baseline_requests BIGINT NOT NULL, baseline_matched BIGINT NOT NULL,
 current_requests BIGINT NOT NULL, current_matched BIGINT NOT NULL,
 status VARCHAR(30) NOT NULL DEFAULT 'pending', attempts BIGINT NOT NULL DEFAULT 0,
 last_attempt_at VARCHAR(40), sent_at VARCHAR(40), error TEXT NOT NULL, created_at VARCHAR(40) NOT NULL,
 UNIQUE KEY coverage_unit_period_domain(soap_account_id,cadence,period_end,domain,ad_unit_id),
 KEY idx_coverage_unit_channel(soap_account_id,domain,ad_unit_id,id),
 CONSTRAINT coverage_unit_account FOREIGN KEY(soap_account_id) REFERENCES soap_accounts(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

DROP TABLE IF EXISTS `coverage_alerts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `coverage_alerts` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `soap_account_id` bigint NOT NULL,
  `report_date` varchar(10) COLLATE utf8mb4_0900_bin NOT NULL,
  `report_hour` bigint NOT NULL,
  `domain` varchar(253) COLLATE utf8mb4_0900_bin NOT NULL,
  `channel_id` bigint NOT NULL,
  `baseline_requests` bigint NOT NULL,
  `baseline_matched` bigint NOT NULL,
  `current_requests` bigint NOT NULL,
  `current_matched` bigint NOT NULL,
  `status` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'pending'),
  `attempts` bigint NOT NULL DEFAULT '0',
  `last_attempt_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `sent_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `error` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_coverage_alerts_1` (`soap_account_id`,`report_date`,`domain`),
  KEY `idx_coverage_channel_domain` (`soap_account_id`,`domain`,`id`),
  CONSTRAINT `coverage_alerts_ibfk_1` FOREIGN KEY (`soap_account_id`) REFERENCES `soap_accounts` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=61 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `dashboard_daily`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `dashboard_daily` (
  `report_date` varchar(10) COLLATE utf8mb4_0900_bin NOT NULL,
  `channel_id` bigint NOT NULL,
  `domain` varchar(253) COLLATE utf8mb4_0900_bin NOT NULL,
  `requests` bigint NOT NULL,
  `matched_requests` bigint NOT NULL,
  `impressions` bigint NOT NULL,
  `clicks` bigint NOT NULL,
  `revenue` double NOT NULL,
  `settled_revenue` double NOT NULL,
  `upstream_revenue` double NOT NULL DEFAULT '0',
  PRIMARY KEY (`report_date`,`channel_id`,`domain`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `dashboard_rest_daily`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `dashboard_rest_daily` (
  `report_date` varchar(10) COLLATE utf8mb4_0900_bin NOT NULL,
  `channel_id` bigint NOT NULL,
  `network_code` varchar(64) COLLATE utf8mb4_0900_bin NOT NULL,
  `domain` varchar(253) COLLATE utf8mb4_0900_bin NOT NULL,
  `requests` bigint NOT NULL,
  `matched_requests` bigint NOT NULL,
  `impressions` bigint NOT NULL,
  `clicks` bigint NOT NULL,
  `revenue` double NOT NULL,
  `settled_revenue` double NOT NULL,
  `upstream_revenue` double NOT NULL DEFAULT '0',
  PRIMARY KEY (`report_date`,`channel_id`,`network_code`,`domain`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `gam_ad_unit_creations`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `gam_ad_unit_creations` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `gam_account_id` bigint NOT NULL,
  `network_code` varchar(64) COLLATE utf8mb4_0900_bin NOT NULL,
  `site_name` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `site_url` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `domain` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `parent_ad_unit` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `display_name` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `ad_unit_code` varchar(512) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  `sizes_json` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `description` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `adsense_enabled` bigint NOT NULL DEFAULT '0',
  `target_window` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `status` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'planned'),
  `provider_id` longtext COLLATE utf8mb4_0900_bin,
  `publish_error` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `created_by` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `published_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_gam_ad_unit_creations_1` (`network_code`,`ad_unit_code`),
  KEY `gam_account_id` (`gam_account_id`),
  CONSTRAINT `gam_ad_unit_creations_ibfk_1` FOREIGN KEY (`gam_account_id`) REFERENCES `soap_accounts` (`id`),
  CONSTRAINT `gam_ad_unit_creations_chk_1` CHECK ((`status` in (_utf8mb4'planned',_utf8mb4'created',_utf8mb4'failed')))
) ENGINE=InnoDB AUTO_INCREMENT=141 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `gam_channel_assignments`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `gam_channel_assignments` (
  `soap_account_id` bigint NOT NULL,
  `channel_id` bigint NOT NULL,
  `effective_from` varchar(10) COLLATE utf8mb4_0900_bin NOT NULL,
  `created_by` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`soap_account_id`,`effective_from`),
  KEY `idx_gam_channel_assignments_date` (`soap_account_id`,`effective_from` DESC),
  KEY `channel_id` (`channel_id`),
  CONSTRAINT `gam_channel_assignments_ibfk_1` FOREIGN KEY (`channel_id`) REFERENCES `channels` (`id`),
  CONSTRAINT `gam_channel_assignments_ibfk_2` FOREIGN KEY (`soap_account_id`) REFERENCES `soap_accounts` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `gam_diagnostic_facts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `gam_diagnostic_facts` (
  `account_id` bigint NOT NULL,
  `network_code` varchar(64) COLLATE utf8mb4_0900_bin NOT NULL,
  `report_date` varchar(10) COLLATE utf8mb4_0900_bin NOT NULL,
  `kind` varchar(32) COLLATE utf8mb4_0900_bin NOT NULL,
  `category` varchar(512) COLLATE utf8mb4_0900_bin NOT NULL,
  `impressions` bigint NOT NULL DEFAULT '0',
  `revenue` double NOT NULL DEFAULT '0',
  `measurable_impressions` bigint NOT NULL DEFAULT '0',
  `viewable_impressions` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`account_id`,`network_code`,`report_date`,`kind`,`category`),
  KEY `idx_gam_diagnostic_lookup` (`report_date`,`kind`,`account_id`),
  CONSTRAINT `gam_diagnostic_facts_ibfk_1` FOREIGN KEY (`account_id`) REFERENCES `soap_accounts` (`id`) ON DELETE CASCADE,
  CONSTRAINT `gam_diagnostic_facts_chk_1` CHECK ((`kind` in (_utf8mb4'device',_utf8mb4'browser',_utf8mb4'demand')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `gam_diagnostic_reports`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `gam_diagnostic_reports` (
  `account_id` bigint NOT NULL,
  `kind` varchar(32) COLLATE utf8mb4_0900_bin NOT NULL,
  `network_code` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `report_name` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `last_synced_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `last_attempt_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `last_error` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  PRIMARY KEY (`account_id`,`kind`),
  CONSTRAINT `gam_diagnostic_reports_ibfk_1` FOREIGN KEY (`account_id`) REFERENCES `soap_accounts` (`id`) ON DELETE CASCADE,
  CONSTRAINT `gam_diagnostic_reports_chk_1` CHECK ((`kind` in (_utf8mb4'device',_utf8mb4'browser',_utf8mb4'demand')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `gam_domain_channel_assignments`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `gam_domain_channel_assignments` (
  `root_domain` varchar(253) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  `channel_id` bigint NOT NULL,
  `effective_from` varchar(10) COLLATE utf8mb4_0900_bin NOT NULL,
  `created_by` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`root_domain`,`effective_from`),
  KEY `idx_gam_domain_channel_assignments_date` (`effective_from` DESC),
  KEY `channel_id` (`channel_id`),
  CONSTRAINT `gam_domain_channel_assignments_ibfk_1` FOREIGN KEY (`channel_id`) REFERENCES `channels` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `import_runs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `import_runs` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `actor_email` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `channel_id` bigint NOT NULL,
  `source_file` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `total_rows` bigint NOT NULL,
  `accepted_rows` bigint NOT NULL,
  `rejected_rows` bigint NOT NULL,
  `status` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `error_summary` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
CREATE TABLE IF NOT EXISTS adx_payment_statements (
  network_code VARCHAR(32) NOT NULL,
  bill_month CHAR(7) NOT NULL,
  currency CHAR(3) NOT NULL,
  gross DECIMAL(18,2) NOT NULL,
  early_deduction DECIMAL(18,2) NOT NULL,
  monthly_deduction DECIMAL(18,2) NOT NULL,
  PRIMARY KEY(network_code,bill_month)
);

DROP TABLE IF EXISTS `link_metadata`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `link_metadata` (
  `network_code` varchar(64) COLLATE utf8mb4_0900_bin NOT NULL,
  `domain` varchar(253) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  `is_manual` bigint NOT NULL DEFAULT '0',
  `monitor_domains_json` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'[]'),
  `channel_id` bigint DEFAULT NULL,
  `notes` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `updated_by` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `updated_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `channel_assigned` bigint NOT NULL DEFAULT '0',
  `channel_start_date` date DEFAULT NULL,
  `adx_txt` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  PRIMARY KEY (`network_code`,`domain`),
  KEY `channel_id` (`channel_id`),
  CONSTRAINT `link_metadata_ibfk_1` FOREIGN KEY (`channel_id`) REFERENCES `channels` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `managed_ad_units`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `managed_ad_units` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `code` varchar(512) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  `name` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `subdomain` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `inventory_type` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `size` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `source_row_json` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'{}'),
  `status` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'planned'),
  `provider_id` longtext COLLATE utf8mb4_0900_bin,
  `created_by` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `description` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `adsense_enabled` bigint NOT NULL DEFAULT '0',
  `placement` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `target_window` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `label` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `gam_network_code` longtext COLLATE utf8mb4_0900_bin,
  `gam_parent_ad_unit` longtext COLLATE utf8mb4_0900_bin,
  `publish_error` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `published_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_managed_ad_units_1` (`code`),
  CONSTRAINT `managed_ad_units_chk_1` CHECK ((`status` in (_utf8mb4'planned',_utf8mb4'created',_utf8mb4'failed')))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `regression_daily_snapshots`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `regression_daily_snapshots` (
  `run_id` bigint NOT NULL,
  `soap_account_id` bigint NOT NULL,
  `report_date` varchar(10) COLLATE utf8mb4_0900_bin NOT NULL,
  `domain` varchar(253) COLLATE utf8mb4_0900_bin NOT NULL,
  `revenue` double NOT NULL,
  `requests` bigint NOT NULL,
  `impressions` bigint NOT NULL,
  `clicks` bigint NOT NULL,
  PRIMARY KEY (`run_id`,`report_date`,`domain`),
  KEY `idx_regression_daily_lookup` (`soap_account_id`,`report_date`,`domain`,`run_id` DESC),
  CONSTRAINT `regression_daily_snapshots_ibfk_1` FOREIGN KEY (`soap_account_id`) REFERENCES `soap_accounts` (`id`) ON DELETE CASCADE,
  CONSTRAINT `regression_daily_snapshots_ibfk_2` FOREIGN KEY (`run_id`) REFERENCES `regression_runs` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `regression_events`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `regression_events` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `run_id` bigint NOT NULL,
  `soap_account_id` bigint NOT NULL,
  `cadence` varchar(32) COLLATE utf8mb4_0900_bin NOT NULL,
  `period_start` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `period_end` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `domain` varchar(253) COLLATE utf8mb4_0900_bin NOT NULL,
  `old_revenue` double NOT NULL,
  `new_revenue` double NOT NULL,
  `old_requests` bigint NOT NULL,
  `new_requests` bigint NOT NULL,
  `old_impressions` bigint NOT NULL,
  `new_impressions` bigint NOT NULL,
  `old_clicks` bigint NOT NULL,
  `new_clicks` bigint NOT NULL,
  `alert_status` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'not_triggered'),
  `alert_error` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `notified_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `drop_start_date` longtext COLLATE utf8mb4_0900_bin,
  `send_attempts` bigint NOT NULL DEFAULT '0',
  `last_attempt_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `alert_old_revenue` double DEFAULT NULL,
  `alert_new_revenue` double DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_regression_events_filter` (`created_at`,`soap_account_id`,`cadence`,`domain`),
  KEY `idx_regression_channel_domain` (`soap_account_id`,`domain`,`id`),
  KEY `soap_account_id` (`soap_account_id`),
  KEY `run_id` (`run_id`),
  CONSTRAINT `regression_events_ibfk_1` FOREIGN KEY (`soap_account_id`) REFERENCES `soap_accounts` (`id`) ON DELETE CASCADE,
  CONSTRAINT `regression_events_ibfk_2` FOREIGN KEY (`run_id`) REFERENCES `regression_runs` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=30476 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `regression_runs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `regression_runs` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `soap_account_id` bigint NOT NULL,
  `cadence` varchar(32) COLLATE utf8mb4_0900_bin NOT NULL,
  `period_start` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `period_end` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `baseline_start` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `baseline_end` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `status` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `detail` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `started_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `finished_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`id`),
  KEY `idx_regression_runs_retention` (`cadence`,`finished_at`),
  KEY `idx_regression_runs_due` (`soap_account_id`,`cadence`,`finished_at`),
  CONSTRAINT `regression_runs_ibfk_1` FOREIGN KEY (`soap_account_id`) REFERENCES `soap_accounts` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=6672 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `regression_settings`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `regression_settings` (
  `id` bigint NOT NULL,
  `feishu_enabled` bigint NOT NULL DEFAULT '0',
  `min_revenue` double NOT NULL DEFAULT '50',
  `min_drop_percent` double NOT NULL DEFAULT '2',
  `webhook_ciphertext` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `updated_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `coverage_drop_points` double NOT NULL DEFAULT '30',
  `coverage_min_requests` bigint NOT NULL DEFAULT '100',
  `coverage_feishu_enabled` bigint NOT NULL DEFAULT '1',
  PRIMARY KEY (`id`),
  CONSTRAINT `regression_settings_chk_1` CHECK ((`id` = 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `regression_snapshots`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `regression_snapshots` (
  `run_id` bigint NOT NULL,
  `domain` varchar(253) COLLATE utf8mb4_0900_bin NOT NULL,
  `revenue` double NOT NULL,
  `requests` bigint NOT NULL,
  `impressions` bigint NOT NULL,
  `clicks` bigint NOT NULL,
  PRIMARY KEY (`run_id`,`domain`),
  CONSTRAINT `regression_snapshots_ibfk_1` FOREIGN KEY (`run_id`) REFERENCES `regression_runs` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `report_api_keys`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `report_api_keys` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `name` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `key_prefix` varchar(512) COLLATE utf8mb4_0900_bin NOT NULL,
  `key_hash` varchar(64) COLLATE utf8mb4_0900_bin NOT NULL,
  `scope` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'account_reports_read'),
  `status` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'active'),
  `created_by` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `revoked_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_report_api_keys_2` (`key_hash`),
  UNIQUE KEY `sqlite_autoindex_report_api_keys_1` (`key_prefix`),
  CONSTRAINT `report_api_keys_chk_1` CHECK ((`status` in (_utf8mb4'active',_utf8mb4'revoked')))
) ENGINE=InnoDB AUTO_INCREMENT=3 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `revenue_facts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `revenue_facts` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `channel_id` bigint NOT NULL,
  `report_date` varchar(10) COLLATE utf8mb4_0900_bin NOT NULL,
  `hour` bigint DEFAULT NULL,
  `url` varchar(512) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT '',
  `domain` varchar(253) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT '',
  `account` varchar(512) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT '',
  `ad_unit` varchar(512) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT '',
  `ad_unit_id` varchar(512) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT '',
  `country` varchar(512) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT '',
  `requests` bigint NOT NULL DEFAULT '0',
  `matched_requests` bigint NOT NULL DEFAULT '0',
  `impressions` bigint NOT NULL DEFAULT '0',
  `clicks` bigint NOT NULL DEFAULT '0',
  `revenue` double NOT NULL DEFAULT '0',
  `source_file` varchar(512) COLLATE utf8mb4_0900_bin NOT NULL,
  `imported_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `raw_json` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'{}'),
  `dimension_digest` binary(32) GENERATED ALWAYS AS (unhex(sha2(concat(sha2(`url`,256),sha2(`account`,256),sha2(`ad_unit`,256),sha2(`ad_unit_id`,256),sha2(`country`,256)),256))) STORED /*!80023 INVISIBLE */,
  PRIMARY KEY (`id`),
  UNIQUE KEY `fact_identity` (`channel_id`,`report_date`,`hour`,`dimension_digest`),
  KEY `idx_revenue_source_domain` (`source_file`(160),`domain`(160)),
  KEY `idx_revenue_dashboard` (`report_date`,`channel_id`,`account`(160),`ad_unit`(160),`domain`(160),`revenue`,`requests`,`matched_requests`,`impressions`,`clicks`),
  KEY `idx_revenue_ad_unit_id` (`ad_unit_id`,`report_date`),
  KEY `idx_revenue_account_unit` (`account`(160),`ad_unit`(160),`report_date`),
  KEY `idx_revenue_domain` (`domain`(160),`report_date`),
  KEY `idx_revenue_scope_date` (`channel_id`,`report_date`),
  CONSTRAINT `revenue_facts_ibfk_1` FOREIGN KEY (`channel_id`) REFERENCES `channels` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=101287213 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `sessions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `sessions` (
  `token_hash` varchar(64) COLLATE utf8mb4_0900_bin NOT NULL,
  `user_id` bigint NOT NULL,
  `expires_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  PRIMARY KEY (`token_hash`),
  KEY `user_id` (`user_id`),
  CONSTRAINT `sessions_ibfk_1` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `soap_accounts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `soap_accounts` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `name` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `network_code` varchar(64) COLLATE utf8mb4_0900_bin NOT NULL,
  `credential_ciphertext` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `api_version` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'v202602'),
  `status` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'untested'),
  `last_test_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `last_test_status` longtext COLLATE utf8mb4_0900_bin,
  `last_test_summary` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `created_by` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `updated_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `rest_report_name` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `rest_channel_id` bigint DEFAULT NULL,
  `rest_upstream_account_id` bigint DEFAULT NULL,
  `rest_money_divisor` bigint DEFAULT NULL,
  `rest_sync_enabled` bigint NOT NULL DEFAULT '0',
  `rest_last_preview_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `rest_last_preview_rows` bigint NOT NULL DEFAULT '0',
  `rest_network_timezone` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `account_email` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `advertiser` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `bd` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `advertiser_share_percent` double NOT NULL DEFAULT '0',
  `operation_status` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'unknown'),
  `enabled` bigint NOT NULL DEFAULT '1',
  `notes` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `channel_locked_to_account` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_soap_accounts_1` (`network_code`)
) ENGINE=InnoDB AUTO_INCREMENT=3 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `soap_sync_runs`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `soap_sync_runs` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `soap_account_id` bigint NOT NULL,
  `channel_id` bigint DEFAULT NULL,
  `window_start` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `window_end` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `status` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `rows_read` bigint NOT NULL DEFAULT '0',
  `rows_written` bigint NOT NULL DEFAULT '0',
  `error` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `started_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `finished_at` varchar(40) COLLATE utf8mb4_0900_bin DEFAULT NULL,
  `stage` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `timings_json` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'{}'),
  PRIMARY KEY (`id`),
  KEY `soap_account_id` (`soap_account_id`),
  CONSTRAINT `soap_sync_runs_ibfk_1` FOREIGN KEY (`soap_account_id`) REFERENCES `soap_accounts` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB AUTO_INCREMENT=5517 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `upstream_accounts`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `upstream_accounts` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `account_key` varchar(512) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  `name` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `share_percent` double NOT NULL DEFAULT '100',
  `status` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'active'),
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `updated_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `soap_account_id` bigint DEFAULT NULL,
  `internal_label` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `advertiser` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  `bd` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_upstream_accounts_1` (`account_key`),
  CONSTRAINT `upstream_accounts_chk_1` CHECK ((`share_percent` between 0 and 100))
) ENGINE=InnoDB AUTO_INCREMENT=4 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `upstream_share_versions`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `upstream_share_versions` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `upstream_account_id` bigint NOT NULL,
  `share_percent` double NOT NULL,
  `effective_from` varchar(10) COLLATE utf8mb4_0900_bin NOT NULL,
  `created_by` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_upstream_share_versions_1` (`upstream_account_id`,`effective_from`),
  CONSTRAINT `upstream_share_versions_ibfk_1` FOREIGN KEY (`upstream_account_id`) REFERENCES `upstream_accounts` (`id`) ON DELETE CASCADE,
  CONSTRAINT `upstream_share_versions_chk_1` CHECK ((`share_percent` between 0 and 100))
) ENGINE=InnoDB AUTO_INCREMENT=391 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
DROP TABLE IF EXISTS `users`;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!50503 SET character_set_client = utf8mb4 */;
CREATE TABLE `users` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `email` varchar(320) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_as_ci NOT NULL,
  `name` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `password_hash` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `role` longtext COLLATE utf8mb4_0900_bin NOT NULL,
  `channel_id` bigint DEFAULT NULL,
  `status` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4'active'),
  `created_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `updated_at` varchar(40) COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (date_format(utc_timestamp(),_utf8mb4'%Y-%m-%d %H:%i:%s')),
  `is_super_admin` bigint NOT NULL DEFAULT '0',
  `sidebar_permissions` longtext COLLATE utf8mb4_0900_bin,
  `company_name` longtext COLLATE utf8mb4_0900_bin NOT NULL DEFAULT (_utf8mb4''),
  PRIMARY KEY (`id`),
  UNIQUE KEY `sqlite_autoindex_users_1` (`email`),
  KEY `channel_id` (`channel_id`),
  CONSTRAINT `users_ibfk_1` FOREIGN KEY (`channel_id`) REFERENCES `channels` (`id`) ON DELETE CASCADE,
  CONSTRAINT `users_chk_1` CHECK ((`role` in (_utf8mb4'admin',_utf8mb4'channel')))
) ENGINE=InnoDB AUTO_INCREMENT=26 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;
/*!40101 SET character_set_client = @saved_cs_client */;
/*!40103 SET TIME_ZONE=@OLD_TIME_ZONE */;

/*!40101 SET SQL_MODE=@OLD_SQL_MODE */;
/*!40014 SET FOREIGN_KEY_CHECKS=@OLD_FOREIGN_KEY_CHECKS */;
/*!40014 SET UNIQUE_CHECKS=@OLD_UNIQUE_CHECKS */;
/*!40101 SET CHARACTER_SET_CLIENT=@OLD_CHARACTER_SET_CLIENT */;
/*!40101 SET CHARACTER_SET_RESULTS=@OLD_CHARACTER_SET_RESULTS */;
/*!40101 SET COLLATION_CONNECTION=@OLD_COLLATION_CONNECTION */;
/*!40111 SET SQL_NOTES=@OLD_SQL_NOTES */;

CREATE TABLE IF NOT EXISTS adx_gam_report_domains (
  network_code VARCHAR(32) CHARACTER SET ascii NOT NULL,
  domain VARCHAR(253) CHARACTER SET ascii NOT NULL,
  PRIMARY KEY (network_code, domain)
) ENGINE=InnoDB;

CREATE TABLE IF NOT EXISTS adx_bill_source_snapshots (
    bill_id BIGINT NOT NULL PRIMARY KEY,
    account_key VARCHAR(255) NOT NULL,
    owner_stamp CHAR(64) NOT NULL,
    facts LONGBLOB NOT NULL,
    FOREIGN KEY (bill_id) REFERENCES adx_monthly_bills(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

