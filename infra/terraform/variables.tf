variable "name" { type = string; default = "rasad-platform" }
variable "aws_region" { type = string; default = "me-south-1" }

output "cluster_name" { value = module.eks.cluster_name }
output "configure_kubectl" { value = "aws eks update-kubeconfig --region ${var.aws_region} --name ${module.eks.cluster_name}" }
