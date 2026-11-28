# Exclude EC2 role credentials from inventory

Facts skips the instance profile and instance identity role credential branches when collecting `ec2_metadata`. This is an intentional exception to the Facter CLI output contract. Ordinary metadata, including role information, stays available.

The collector checks each branch before requesting it, which keeps credential values out of snapshots, formatter output, and cache writes. Groups containing EC2 metadata use a distinct cache version. Discovery discards older groups with EC2 metadata before serving them, including groups that also contain unrelated facts.

Code that needs role credentials should use the AWS SDK credential provider chain. Review access to previously exported inventories separately. Upgrading Facts protects subsequent collection and cache reads.
