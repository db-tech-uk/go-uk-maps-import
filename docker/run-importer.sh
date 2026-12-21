#!/bin/sh
cd /app

go run main.go -v -dbhost mysql -dbport 3306 -datafolder testdata -cleardown

go run main.go -vv -dbhost mysql -dbport 3306 -datafolder testdata -cleardown -auto

go run main.go -vvv -dbhost mysql -dbport 3306 -datafolder testdata -cleardown -usefiles